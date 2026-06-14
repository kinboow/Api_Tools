package localtools

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestLoadSpecsCoversEveryDetectedAPIDocExactlyOnce(t *testing.T) {
	root := filepath.Join("..", "..", "API文档归档", "API文档归档")

	expected, err := collectExpectedDocPaths(root)
	if err != nil {
		t.Fatalf("collectExpectedDocPaths failed: %v", err)
	}
	if len(expected) == 0 {
		t.Fatal("expected at least one API doc")
	}

	specs, err := LoadSpecs(root)
	if err != nil {
		t.Fatalf("LoadSpecs failed: %v", err)
	}
	if len(specs) != len(expected) {
		t.Fatalf("spec count mismatch: got %d, want %d", len(specs), len(expected))
	}

	seenNames := make(map[string]string, len(specs))
	seenDocs := make(map[string]ToolSpec, len(specs))
	for _, spec := range specs {
		if spec.Name == "" {
			t.Fatalf("empty tool name for doc %s", spec.DocPath)
		}
		if spec.Method == "" {
			t.Fatalf("empty method for tool %s", spec.Name)
		}
		if spec.Endpoint == "" {
			t.Fatalf("empty endpoint for tool %s", spec.Name)
		}
		if oldDoc, ok := seenNames[spec.Name]; ok {
			t.Fatalf("duplicate tool name %s for docs %s and %s", spec.Name, oldDoc, spec.DocPath)
		}
		seenNames[spec.Name] = spec.DocPath
		if _, ok := expected[spec.DocPath]; !ok {
			t.Fatalf("unexpected spec doc path: %s", spec.DocPath)
		}
		if oldSpec, ok := seenDocs[spec.DocPath]; ok {
			t.Fatalf("duplicate doc path %s for tools %s and %s", spec.DocPath, oldSpec.Name, spec.Name)
		}
		seenDocs[spec.DocPath] = spec
	}

	missing := make([]string, 0)
	for docPath := range expected {
		if _, ok := seenDocs[docPath]; !ok {
			missing = append(missing, docPath)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("missing specs for docs: %v", missing)
	}
}

func TestLoadReportSyncSpecsUsesOnlyImplementedAPITools(t *testing.T) {
	root := filepath.Join("..", "..", "API文档归档", "API文档归档")

	specs, err := LoadReportSyncSpecs(root)
	if err != nil {
		t.Fatalf("LoadReportSyncSpecs failed: %v", err)
	}
	if len(specs) != 3 {
		t.Fatalf("spec count = %d, want 3", len(specs))
	}

	seen := make(map[string]ToolSpec, len(specs))
	for _, spec := range specs {
		seen[spec.Name] = spec
		if !strings.HasPrefix(spec.DocPath, "internal/") && spec.Name != feiyuLeadToolName {
			t.Fatalf("report sync must not call doc-scanned specs except implemented Feiyu sync: %s", spec.DocPath)
		}
	}

	if seen[qianchuanCustomReportToolName].Endpoint != qianchuanCustomReportEndpoint {
		t.Fatalf("qianchuan endpoint = %s, want %s", seen[qianchuanCustomReportToolName].Endpoint, qianchuanCustomReportEndpoint)
	}
	if seen[marketingCustomReportToolName].Endpoint != marketingCustomReportEndpoint {
		t.Fatalf("marketing endpoint = %s, want %s", seen[marketingCustomReportToolName].Endpoint, marketingCustomReportEndpoint)
	}
	if seen[feiyuLeadToolName].Endpoint != feiyuLeadEndpoint {
		t.Fatalf("feiyu endpoint = %s, want %s", seen[feiyuLeadToolName].Endpoint, feiyuLeadEndpoint)
	}
}

func TestLoadSpecsIncludesOAuthAdvertiserGetAndMatchesAISimplifiedNames(t *testing.T) {
	root := filepath.Join("..", "..", "API文档归档", "API文档归档")
	specs, err := LoadSpecs(root)
	if err != nil {
		t.Fatalf("LoadSpecs failed: %v", err)
	}
	service := &Service{specs: specsByName(specs)}

	cases := map[string]string{
		"ad_oauth2_advertiser_get": "巨量引擎-巨量营销-全部接口/Oauth2.0授权/获取已授权账户.md",
	}
	for requestName, wantDocPath := range cases {
		got, ok := service.fuzzyMatchSpec(requestName)
		if !ok {
			t.Fatalf("expected fuzzy match for %s", requestName)
		}
		if got.DocPath != wantDocPath {
			t.Fatalf("fuzzy match for %s doc = %s, want %s", requestName, got.DocPath, wantDocPath)
		}
	}
}

func TestFuzzyMatchSpecMatchesAISimplifiedToolNames(t *testing.T) {
	service := &Service{specs: map[string]ToolSpec{
		"ad_ad_oceanengine_com_open_api_2_oauth2_advertiser_get_doc_11111111": {
			Name:     "ad_ad_oceanengine_com_open_api_2_oauth2_advertiser_get_doc_11111111",
			Provider: "ad",
		},
		"qianchuan_ad_oceanengine_com_open_api_2_oauth2_advertiser_get_doc_22222222": {
			Name:     "qianchuan_ad_oceanengine_com_open_api_2_oauth2_advertiser_get_doc_22222222",
			Provider: "qianchuan",
		},
		"ad_ad_oceanengine_com_open_api_2_user_info_doc_33333333": {
			Name:     "ad_ad_oceanengine_com_open_api_2_user_info_doc_33333333",
			Provider: "ad",
		},
		"ad_ad_oceanengine_com_open_api_2_advertiser_info_doc_44444444": {
			Name:     "ad_ad_oceanengine_com_open_api_2_advertiser_info_doc_44444444",
			Provider: "ad",
		},
	}}

	cases := map[string]string{
		"ad_oauth2_advertiser_get":        "ad_ad_oceanengine_com_open_api_2_oauth2_advertiser_get_doc_11111111",
		"qianchuan_oauth2_advertiser_get": "qianchuan_ad_oceanengine_com_open_api_2_oauth2_advertiser_get_doc_22222222",
		"ad_user_info_v2":                 "ad_ad_oceanengine_com_open_api_2_user_info_doc_33333333",
		"ad_advertiser_info_v2":           "ad_ad_oceanengine_com_open_api_2_advertiser_info_doc_44444444",
	}

	for requestName, wantName := range cases {
		got, ok := service.fuzzyMatchSpec(requestName)
		if !ok {
			t.Fatalf("expected fuzzy match for %s", requestName)
		}
		if got.Name != wantName {
			t.Fatalf("fuzzy match for %s = %s, want %s", requestName, got.Name, wantName)
		}
	}
}

func collectExpectedDocPaths(root string) (map[string]struct{}, error) {
	items := map[string]struct{}{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Ext(path) != ".md" || filepath.Base(path) == "00_概述.md" {
			return nil
		}
		contentBytes, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		content := string(contentBytes)
		if !looksLikeAPIDoc(content) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		items[filepath.ToSlash(rel)] = struct{}{}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}
