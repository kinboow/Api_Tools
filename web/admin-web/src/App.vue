<template>
  <main v-if="oauthCallbackState.visible" class="oauth-callback-page">
    <section class="oauth-callback-card">
      <div class="oauth-callback-icon" :class="`is-${oauthCallbackState.status}`">
        <el-icon v-if="oauthCallbackState.status === 'success'"><CircleCheckFilled /></el-icon>
        <el-icon v-else-if="oauthCallbackState.status === 'error'"><CircleCloseFilled /></el-icon>
        <el-icon v-else class="is-loading"><Loading /></el-icon>
      </div>
      <h1>{{ oauthCallbackState.title }}</h1>
      <p>{{ oauthCallbackState.message }}</p>
      <small>页面将在 {{ oauthCallbackState.countdown }} 秒后自动返回授权页面</small>
    </section>
  </main>

  <main v-else-if="!isLoggedIn" class="login-page">
    <header class="login-header">
      <img class="header-logo" src="/logo.png" alt="logo" />
      <span>店灵Ai</span>
    </header>

    <section class="login-shell">
      <div class="login-info">
        <h1>店灵<span>Ai</span></h1>
        <p class="login-info-subtitle">你的巨量引擎智能投放管理中台</p>
        <div class="feature-grid">
          <article class="feature-card">
            <div class="feature-icon"><el-icon><ChatDotRound /></el-icon></div>
            <h3>智能会话</h3>
            <p>支持自然语言连接巨量引擎 MCP，快速完成工具调用和管理。</p>
          </article>
          <article class="feature-card">
            <div class="feature-icon"><el-icon><Connection /></el-icon></div>
            <h3>多模型支持</h3>
            <p>集成 Gemini、OpenAI 等主流模型，可扩展工具编排能力。</p>
          </article>
          <article class="feature-card">
            <div class="feature-icon"><el-icon><DataAnalysis /></el-icon></div>
            <h3>数据管理</h3>
            <p>支持 OAuth、Token、工具列表和上游 MCP 的统一管理。</p>
          </article>
          <article class="feature-card">
            <div class="feature-icon"><el-icon><Grid /></el-icon></div>
            <h3>插件生态</h3>
            <p>自定义 MCP 工具范围，支持下游系统安全调用。</p>
          </article>
        </div>
      </div>

      <section class="login-card">
        <h2 class="login-card-title">
          <span class="login-card-title-line">欢迎登录</span>
          <span class="login-card-title-line is-subtitle">店灵AI工作台</span>
        </h2>
        <el-form class="login-form" @keyup.enter="login">
          <el-form-item>
            <el-input v-model="loginForm.username" placeholder="请输入账户" clearable>
              <template #prefix><el-icon><User /></el-icon></template>
            </el-input>
          </el-form-item>
          <el-form-item>
            <el-input v-model="loginForm.password" type="password" show-password placeholder="请输入密码">
              <template #prefix><el-icon><Lock /></el-icon></template>
            </el-input>
          </el-form-item>
          <el-form-item>
            <div class="captcha-row">
              <el-input v-model="loginForm.captchaInput" placeholder="请输入图形验证码" clearable />
              <button class="captcha-image-button" type="button" @click="refreshCaptcha" title="点击刷新验证码">
                <img :src="captchaSvgUrl" alt="captcha" class="captcha-image" />
              </button>
            </div>
          </el-form-item>
          <div class="login-options">
            <el-checkbox v-model="loginForm.rememberMe">记住密码</el-checkbox>
          </div>
          <el-button class="login-button" type="primary" :loading="loginLoading" @click="login">
            <el-icon><Right /></el-icon>
            登录
          </el-button>
        </el-form>
      </section>
    </section>

    <footer class="login-footer">店灵Ai · 智能广告投放与 MCP 管理系统</footer>
  </main>

  <main v-else class="admin-layout">
    <div class="admin-sidebar-shell">
      <aside class="admin-sidebar">
        <div class="sidebar-menu">
          <section v-for="group in visibleMenuGroups" :key="group.title" class="sidebar-group">
            <div class="sidebar-group-title">{{ group.title }}</div>
            <button
              v-for="item in group.items"
              :key="item.key"
              class="sidebar-menu-item"
              :class="{ active: activeSection === item.key }"
              type="button"
              @click="setActiveSection(item.key)"
            >
              <el-icon><component :is="item.icon" /></el-icon>
              <span>{{ item.label }}</span>
            </button>
          </section>
        </div>
        <el-tooltip placement="right-end" :show-after="120">
          <template #content>
            <div class="sidebar-platform-tooltip">
              <div class="sidebar-platform-tooltip-title">平台连接状态</div>
              <div
                v-for="item in platformConnectionDetails"
                :key="item.key"
                class="sidebar-platform-tooltip-item"
              >
                <span>{{ item.label }}</span>
                <strong :class="item.authorized ? 'is-connected' : 'is-disconnected'">
                  {{ item.authorized ? '已授权' : '未授权' }}
                </strong>
              </div>
            </div>
          </template>
          <div class="sidebar-platform-status">
            <span class="sidebar-platform-status-label">平台连接状态</span>
            <strong>{{ connectedPlatformSummary }}</strong>
          </div>
        </el-tooltip>
      </aside>
    </div>

    <section class="admin-main">
      <header class="admin-topbar">
        <div class="admin-topbar-inner">
          <div class="topbar-actions">
            <div class="topbar-search">
              <el-icon><Search /></el-icon>
              <input type="text" placeholder="输入关键词或问题" />
            </div>
            <el-popover placement="bottom-end" :width="220" trigger="click" popper-class="topbar-user-popover">
              <template #reference>
                <button class="topbar-user" type="button">
                  <div class="topbar-user-avatar">
                    <el-icon><UserFilled /></el-icon>
                  </div>
                  <div class="topbar-user-meta">
                    <strong>{{ currentUserName }}</strong>
                    <span>{{ currentUserAccount }}</span>
                  </div>
                  <el-icon class="topbar-user-arrow"><ArrowDown /></el-icon>
                </button>
              </template>
              <div class="topbar-user-popover-card">
                <div class="topbar-user-popover-label">当前登录用户</div>
                <div class="topbar-user-popover-main">
                  <div class="topbar-user-avatar is-popover">
                    <el-icon><UserFilled /></el-icon>
                  </div>
                  <div class="topbar-user-popover-meta">
                    <strong>{{ currentUserName }}</strong>
                    <span>{{ currentUserMeta }}</span>
                  </div>
                </div>
                <button class="topbar-user-popover-logout" type="button" @click="logout()">
                  <el-icon><SwitchButton /></el-icon>
                  <span>退出登录</span>
                </button>
              </div>
            </el-popover>
          </div>
        </div>
      </header>

      <section class="admin-content-panel">
        <section class="content-shell">
    <el-card v-if="activeSection === 'dashboard'" id="dashboard" class="card" shadow="never">
      <template #header>
        <div class="card-header-row">
          <span>数据看板</span>
          <div class="header-actions">
            <el-button :loading="logsLoading || upstreamsLoading" @click="bootstrapAdminData">刷新看板</el-button>
          </div>
        </div>
      </template>
      <el-row :gutter="16" class="dashboard-stats-row">
        <el-col :xs="24" :sm="12" :lg="6">
          <div class="dashboard-stat-card">
            <span class="dashboard-stat-label">总调用量</span>
            <strong>{{ callLogs.length }}</strong>
            <small>近 1000 条日志汇总</small>
          </div>
        </el-col>
        <el-col :xs="24" :sm="12" :lg="6">
          <div class="dashboard-stat-card is-success">
            <span class="dashboard-stat-label">成功调用</span>
            <strong>{{ successLogCount }}</strong>
            <small>成功率 {{ dashboardSuccessRate }}%</small>
          </div>
        </el-col>
        <el-col :xs="24" :sm="12" :lg="6">
          <div class="dashboard-stat-card is-warning">
            <span class="dashboard-stat-label">异常调用</span>
            <strong>{{ errorLogCount }}</strong>
            <small>需关注失败与超时</small>
          </div>
        </el-col>
        <el-col :xs="24" :sm="12" :lg="6">
          <div class="dashboard-stat-card is-accent">
            <span class="dashboard-stat-label">已授权平台</span>
            <strong>{{ connectedPlatformSummary }}</strong>
            <small>已接入 {{ authorizedPlatformNamesText }}</small>
          </div>
        </el-col>
      </el-row>

      <el-row :gutter="16" class="dashboard-grid-row">
        <el-col :xs="24" :lg="14">
          <div class="dashboard-panel">
            <div class="dashboard-panel-header">
              <h3>接口调用热度</h3>
              <span>按工具调用次数排序</span>
            </div>
            <el-empty v-if="dashboardTopTools.length === 0" description="暂无调用数据" />
            <div v-else class="dashboard-ranking-list">
              <div v-for="item in dashboardTopTools" :key="item.name" class="dashboard-ranking-item">
                <div class="dashboard-ranking-main">
                  <strong>{{ item.name }}</strong>
                  <span>{{ item.count }} 次调用</span>
                </div>
                <el-progress :percentage="item.percent" :stroke-width="10" />
              </div>
            </div>
          </div>
        </el-col>
        <el-col :xs="24" :lg="10">
          <div class="dashboard-panel">
            <div class="dashboard-panel-header">
              <h3>服务状态</h3>
              <span>管理端、MCP 与授权状态概览</span>
            </div>
            <div class="dashboard-health-list">
              <div v-for="item in serviceHealthCards" :key="item.key" class="dashboard-health-item">
                <div>
                  <strong>{{ item.label }}</strong>
                  <p>{{ item.description }}</p>
                </div>
                <el-tag :type="item.statusType">{{ item.statusText }}</el-tag>
              </div>
            </div>
          </div>
        </el-col>
      </el-row>

      <el-row :gutter="16" class="dashboard-grid-row">
        <el-col :xs="24" :lg="12">
          <div class="dashboard-panel">
            <div class="dashboard-panel-header">
              <h3>平台授权分布</h3>
              <span>按当前保存的 OAuth 凭据统计</span>
            </div>
            <div class="dashboard-plat-list">
              <div v-for="item in platformConnectionDetails" :key="item.key" class="dashboard-plat-item">
                <div>
                  <strong>{{ item.label }}</strong>
                  <p>{{ item.authorized ? '已保存开发者配置或授权记录' : '尚未授权' }}</p>
                </div>
                <el-tag :type="item.authorized ? 'success' : 'info'">{{ item.authorized ? '已授权' : '未授权' }}</el-tag>
              </div>
            </div>
          </div>
        </el-col>
        <el-col :xs="24" :lg="12">
          <div class="dashboard-panel">
            <div class="dashboard-panel-header">
              <h3>调用来源 IP 排行</h3>
              <span>Top 10 调用方 IP</span>
            </div>
            <div v-if="dashboardTopCallerIPs.length === 0" class="dashboard-note-list">
              <el-empty description="暂无 IP 调用记录" :image-size="48" />
            </div>
            <div v-else class="dashboard-ip-ranking">
              <div v-for="(item, idx) in dashboardTopCallerIPs" :key="item.ip" class="ip-rank-row">
                <span class="ip-rank-index" :class="{ 'ip-rank-top3': idx < 3 }">{{ idx + 1 }}</span>
                <span class="ip-rank-addr">{{ item.ip }}</span>
                <el-progress :percentage="item.percent" :show-text="false" :stroke-width="8" style="flex:1;margin:0 10px" />
                <span class="ip-rank-count">{{ item.count }} 次</span>
              </div>
            </div>
          </div>
        </el-col>
      </el-row>
    </el-card>

    <el-card v-if="activeSection === 'authorize'" id="authorize" class="card" shadow="never">
      <template #header>
        <div class="card-header-row">
          <span>授权中心</span>
          <div class="header-actions">
            <el-button @click="loadCredentials">刷新授权</el-button>
            <el-button type="primary" :loading="oauthLoading" @click="generateAuthorizeUrl">生成授权链接</el-button>
          </div>
        </div>
      </template>
      <el-alert
        class="oauth-tip"
        type="info"
        show-icon
        :closable="false"
        title="上方选择平台后，可查看已授权店铺/广告主、生成授权链接，或通过官方 API Key 方式接入。"
      />
      <div class="platform-switch-bar">
        <span class="platform-switch-label">当前平台</span>
        <el-radio-group v-model="oauthForm.provider">
          <el-radio-button v-for="item in platformOptions" :key="item.value" :label="item.value">{{ item.label }}</el-radio-button>
        </el-radio-group>
      </div>

      <el-row :gutter="16">
        <el-col :xs="24" :lg="13">
          <div class="dashboard-panel authorize-panel">
            <div class="dashboard-panel-header">
              <h3>OAuth 授权接入</h3>
              <span>开发者授权回调 + 自动换取 Token</span>
            </div>
            <el-form label-width="150px" class="oauth-form compact-form">
              <el-form-item label="APP 配置状态">
                <el-tag v-if="currentCredential" type="success">当前平台已保存 APP 配置</el-tag>
                <el-tag v-else type="info">当前平台未保存 APP 配置</el-tag>
              </el-form-item>
              <el-form-item label="APP ID">
                <el-input v-model="oauthForm.appId" placeholder="请输入开发者后台的 APP ID" />
              </el-form-item>
              <el-form-item label="APP 密钥 Secret">
                <el-input v-model="oauthForm.secret" type="password" show-password placeholder="请输入 APP Secret" />
              </el-form-item>
              <el-form-item label="推荐回调地址">
                <el-input :model-value="currentCallbackUrl" readonly />
              </el-form-item>
              <el-form-item label="授权范围 scope">
                <el-input v-model="oauthForm.scope" placeholder="可选；留空代表使用平台默认权限范围" />
              </el-form-item>
              <el-form-item label="auth_code">
                <el-input v-model="oauthForm.authCode" placeholder="仅在无法自动回调时手动填写" />
              </el-form-item>
              <el-form-item label="注册选项">
                <el-checkbox v-model="oauthForm.allowUpdate">自动更新上游 Token</el-checkbox>
                <el-checkbox v-model="oauthForm.syncTools">注册后同步工具</el-checkbox>
                <el-checkbox v-model="oauthForm.saveCredential">保存开发者配置</el-checkbox>
              </el-form-item>
              <el-form-item>
                <el-button type="primary" :loading="oauthLoading" @click="generateAuthorizeUrl">生成授权链接</el-button>
                <el-button type="success" :loading="oauthLoading" @click="exchangeAndRegister">换取 Token 并注册</el-button>
              </el-form-item>
            </el-form>
            <div v-if="authorizeUrl" class="authorize-box">
              <h3>授权链接</h3>
              <el-input v-model="authorizeUrl" type="textarea" :rows="3" readonly />
              <div class="actions">
                <el-button type="primary" @click="openAuthorizeUrl">打开授权页面</el-button>
                <el-button @click="copyAuthorizeUrl">复制授权链接</el-button>
              </div>
            </div>
          </div>
        </el-col>
        <el-col :xs="24" :lg="11">
          <div class="dashboard-panel authorize-panel">
            <div class="dashboard-panel-header">
              <h3>官方 API Key 授权</h3>
              <span>适用于直接接入官方 MCP 地址</span>
            </div>
            <el-form label-width="120px" class="oauth-form compact-form">
              <el-form-item label="上游名称">
                <el-input v-model="officialForm.name" placeholder="例如：巨量营销 AD 官方 MCP" />
              </el-form-item>
              <el-form-item label="API Key">
                <el-input v-model="officialForm.apiKey" type="password" show-password placeholder="请输入官方页面生成的 API Key" />
              </el-form-item>
              <el-form-item label="Tool-Range">
                <el-input v-model="officialForm.toolRange" type="textarea" :rows="2" placeholder="可选；限制工具范围" />
              </el-form-item>
              <el-form-item label="官方 URL">
                <el-input :model-value="officialMcpUrl" readonly />
              </el-form-item>
              <el-form-item label="启用状态">
                <el-switch v-model="officialForm.enabled" />
              </el-form-item>
              <el-form-item>
                <el-button type="primary" :loading="officialLoading" @click="saveOfficialUpstream">保存官方 MCP 接入</el-button>
              </el-form-item>
            </el-form>
            <div v-if="officialResultText" class="authorize-box">
              <h3>保存结果</h3>
              <pre class="json">{{ officialResultText }}</pre>
            </div>
          </div>
        </el-col>
      </el-row>
    </el-card>

    <el-card v-if="activeSection === 'authorizedAssets'" id="authorizedAssets" class="card" shadow="never">
      <template #header>
        <div class="card-header-row">
          <span>已授权店铺 / 广告主</span>
          <div class="header-actions">
            <el-button @click="loadCredentials">刷新列表</el-button>
          </div>
        </div>
      </template>
      <div class="platform-switch-bar">
        <span class="platform-switch-label">平台筛选</span>
        <el-radio-group v-model="authorizationPlatformFilter">
          <el-radio-button label="all">全部平台</el-radio-button>
          <el-radio-button v-for="item in platformOptions" :key="item.value" :label="item.value">{{ item.label }}</el-radio-button>
        </el-radio-group>
      </div>
      <el-empty v-if="filteredAuthorizedAdvertisers.length === 0" description="暂无已授权店铺/广告主；请先完成平台授权" />
      <el-table v-else :data="filteredAuthorizedAdvertisers" class="table" border>
        <el-table-column prop="providerLabel" label="平台" width="140" />
        <el-table-column prop="advertiserId" label="店铺/广告主 ID" min-width="180" />
        <el-table-column prop="advertiserName" label="名称" min-width="220" show-overflow-tooltip />
        <el-table-column prop="accountRole" label="角色" width="140" show-overflow-tooltip />
        <el-table-column prop="appId" label="APP ID" min-width="160" show-overflow-tooltip />
        <el-table-column prop="credentialId" label="授权记录 ID" min-width="180" show-overflow-tooltip />
      </el-table>
    </el-card>

    <el-card v-if="activeSection === 'platformSettings'" id="platformSettings" class="card" shadow="never">
      <template #header>
        <div class="card-header-row">
          <span>系统设置</span>
          <div class="header-actions">
            <el-button @click="applySavedConfig">载入当前平台配置</el-button>
            <el-button type="primary" :loading="oauthLoading" @click="saveAppConfig">保存平台配置</el-button>
          </div>
        </div>
      </template>
      <div class="platform-switch-bar">
        <span class="platform-switch-label">配置平台</span>
        <el-radio-group v-model="oauthForm.provider">
          <el-radio-button v-for="item in platformOptions" :key="item.value" :label="item.value">{{ item.label }}</el-radio-button>
        </el-radio-group>
      </div>
      <el-form label-width="170px" class="oauth-form">
        <el-form-item label="当前保存状态">
          <el-tag v-if="currentCredential" type="success">当前平台已保存开发者配置</el-tag>
          <el-tag v-else type="info">当前平台暂无已保存配置</el-tag>
        </el-form-item>
        <el-form-item label="App ID">
          <el-input v-model="oauthForm.appId" placeholder="请输入当前平台 App ID" />
        </el-form-item>
        <el-form-item label="App Secret">
          <el-input v-model="oauthForm.secret" type="password" show-password placeholder="请输入当前平台 App Secret" />
        </el-form-item>
        <el-form-item label="回调地址 Redirect URI">
          <el-input v-model="oauthForm.redirectUri" placeholder="留空则使用推荐回调地址" />
          <p class="help-text">推荐：{{ currentCallbackUrl }}</p>
        </el-form-item>
        <el-form-item label="授权范围 scope">
          <el-input v-model="oauthForm.scope" placeholder="可选；不填则使用平台默认范围" />
        </el-form-item>
        <el-form-item label="敏感物料授权">
          <el-select v-model="oauthForm.materialAuth" placeholder="可选" clearable>
            <el-option label="不传" value="" />
            <el-option label="展示敏感物料授权选项 material_auth=1" value="1" />
            <el-option label="不展示 material_auth=0" value="0" />
          </el-select>
        </el-form-item>
        <el-form-item label="授权 URL Base">
          <el-input v-model="oauthForm.authorizationBaseUrl" placeholder="默认授权页地址" />
        </el-form-item>
        <el-form-item label="Tool-Range">
          <el-input v-model="oauthForm.toolRange" type="textarea" :rows="3" placeholder="可选；平台允许的工具范围" />
        </el-form-item>
      </el-form>
      <div v-if="oauthResultText" class="authorize-box">
        <h3>最近一次保存结果</h3>
        <pre class="json">{{ oauthResultText }}</pre>
      </div>
    </el-card>

    <el-card v-if="activeSection === 'keyManagement'" id="keyManagement" class="card" shadow="never">
      <template #header>
        <div class="card-header-row">
          <span>密钥管理</span>
          <div class="header-actions">
            <el-button @click="addMockApiKey">新增密钥</el-button>
          </div>
        </div>
      </template>
      <el-alert
        class="oauth-tip"
        type="warning"
        show-icon
        :closable="false"
        title="当前先落地前端页面骨架与交互占位。下一步会补充后端 API 与数据库 CRUD，使外部系统可管理多个 MCP 接入密钥。"
      />
      <el-table :data="apiKeys" class="table" border>
        <el-table-column prop="name" label="密钥名称" min-width="180" />
        <el-table-column prop="maskedKey" label="密钥值" min-width="220" show-overflow-tooltip />
        <el-table-column prop="statusText" label="状态" width="100">
          <template #default="scope">
            <el-tag :type="scope.row.enabled ? 'success' : 'info'">{{ scope.row.statusText }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="scope" label="访问范围" min-width="220" show-overflow-tooltip />
        <el-table-column prop="updatedAt" label="更新时间" width="180" />
      </el-table>
    </el-card>

    <el-card v-if="activeSection === 'upstreams'" id="upstreams" class="card" shadow="never">
      <template #header>上游 MCP 列表</template>
      <div class="actions">
        <el-button :loading="upstreamsLoading" @click="loadUpstreams">刷新上游列表</el-button>
        <el-button type="warning" @click="refreshTokensNow">立即刷新即将过期 Token</el-button>
      </div>
      <p v-if="upstreamsError" class="error-text">{{ upstreamsError }}</p>
      <el-empty v-if="!upstreamsLoading && upstreams.length === 0" description="暂无上游 MCP；请先完成 OAuth 授权回调或手动注册上游" />
      <el-table v-else :data="upstreams" class="table" border>
        <el-table-column prop="name" label="名称" min-width="170" />
        <el-table-column prop="namespace" label="命名空间" width="130" />
        <el-table-column prop="providerType" label="类型" min-width="170" />
        <el-table-column prop="baseUrl" label="地址" min-width="260" show-overflow-tooltip />
        <el-table-column prop="enabled" label="启用" width="90" />
        <el-table-column label="操作" width="220">
          <template #default="scope">
            <el-button size="small" @click="syncTools(scope.row)">同步工具</el-button>
            <el-button size="small" @click="loadTools(scope.row)">查看工具</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div v-if="toolsText" class="authorize-box">
        <h3>已发布工具列表</h3>
        <el-alert
          v-if="tools.length <= 10"
          class="oauth-tip"
          type="warning"
          show-icon
          :closable="false"
          title="当前官方 MCP 返回的工具数量较少，通常不是前端刷新问题，而是官方按 APP 权限、授权账号权限或 Tool-Range 返回了当前 Token 可用工具。"
        />
        <pre class="json">{{ toolsText }}</pre>
      </div>
    </el-card>

    <el-card v-if="activeSection === 'mcpTester'" id="mcpTester" class="card" shadow="never">
      <template #header>
        <div class="card-header-row">
          <span>DeepSeek MCP 测试</span>
          <div class="header-actions">
            <el-button @click="loadAllPublishedTools">刷新工具列表</el-button>
            <el-button type="primary" :loading="deepseekLoading" @click="runDeepSeekMCPTest">发送测试请求</el-button>
          </div>
        </div>
      </template>
      <el-alert
        class="oauth-tip"
        type="info"
        show-icon
        :closable="false"
        title="这个页面通过 DeepSeek Chat Completions + 已发布 MCP 工具进行联调，可用于验证模型是否能正常识别并调用 MCP 工具。"
      />
      <el-form label-width="120px" class="oauth-form management-form">
        <el-form-item label="AI Key">
          <el-input v-model="deepseekForm.apiKey" type="password" show-password placeholder="可选；优先使用这里填写的 AI Key，不依赖服务端环境变量" />
        </el-form-item>
        <el-form-item label="测试问题">
          <el-input v-model="deepseekForm.message" type="textarea" :rows="4" placeholder="请输入测试问题，例如：帮我调用某个工具并解释返回结果" />
        </el-form-item>
        <el-form-item label="系统提示词">
          <el-input v-model="deepseekForm.systemPrompt" type="textarea" :rows="3" placeholder="可选；覆盖默认调度提示词" />
        </el-form-item>
        <el-form-item label="最大调用轮次">
          <el-input v-model.number="deepseekForm.maxToolCalls" type="number" min="1" max="20" />
        </el-form-item>
        <el-form-item label="可用工具">
          <el-checkbox-group v-model="deepseekForm.toolNames">
            <el-checkbox v-for="tool in publishedTools" :key="tool.name" :label="tool.name">{{ tool.name }}</el-checkbox>
          </el-checkbox-group>
        </el-form-item>
        <el-form-item>
          <el-button :loading="deepseekLoading" type="primary" @click="runDeepSeekMCPTest">发送测试请求</el-button>
          <el-button @click="fillDeepSeekDemoPrompt">填充示例</el-button>
          <el-button @click="clearDeepSeekResult">清空结果</el-button>
        </el-form-item>
      </el-form>
      <div class="dashboard-grid-row deepseek-tester-grid">
        <div class="dashboard-panel authorize-panel">
          <div class="dashboard-panel-header">
            <h3>已发布工具</h3>
            <span>从管理端已同步的工具集合中选择</span>
          </div>
          <el-empty v-if="publishedTools.length === 0" description="暂无已发布工具；请先去上游 MCP 页面同步工具" />
          <div v-else class="permission-tags">
            <el-tag v-for="tool in publishedTools" :key="tool.name" class="permission-tag" size="small" :type="deepseekForm.toolNames.includes(tool.name) ? 'primary' : 'info'">
              {{ tool.name }}
            </el-tag>
          </div>
        </div>
        <div class="dashboard-panel authorize-panel">
          <div class="dashboard-panel-header">
            <h3>模型回复</h3>
            <span>{{ deepseekResult?.model || '等待测试' }}</span>
          </div>
          <el-empty v-if="!deepseekResult" description="发送测试请求后，这里会展示模型回复与工具调用结果" />
          <template v-else>
            <el-descriptions :column="1" border>
              <el-descriptions-item label="模型">{{ deepseekResult.model || '-' }}</el-descriptions-item>
              <el-descriptions-item label="响应 ID">{{ deepseekResult.responseId || '-' }}</el-descriptions-item>
              <el-descriptions-item label="工具调用数">{{ deepseekResult.toolCalls?.length || 0 }}</el-descriptions-item>
              <el-descriptions-item label="总 Token">{{ deepseekResult.usage?.totalTokens ?? '-' }}</el-descriptions-item>
              <el-descriptions-item label="输入 Token">{{ deepseekResult.usage?.promptTokens ?? '-' }}</el-descriptions-item>
              <el-descriptions-item label="输出 Token">{{ deepseekResult.usage?.completionTokens ?? '-' }}</el-descriptions-item>
              <el-descriptions-item label="推理 Token">{{ deepseekResult.usage?.completionDetails?.reasoningTokens ?? '-' }}</el-descriptions-item>
            </el-descriptions>
            <h4>回复内容</h4>
            <pre class="json">{{ deepseekResult.reply || '（空）' }}</pre>
            <h4>推理内容</h4>
            <pre class="json">{{ deepseekResult.reasoning || '（无）' }}</pre>
            <h4>工具调用明细</h4>
            <pre class="json">{{ formatJSON(deepseekResult.toolCalls || []) }}</pre>
          </template>
        </div>
      </div>
    </el-card>
 
 
    <el-card v-if="activeSection === 'logs'" id="logs" class="card" shadow="never">
      <template #header>
        <div class="card-header-row">
          <span>MCP 调用日志</span>
          <div class="header-actions">
            <el-button :loading="logsLoading" @click="loadCallLogs">刷新日志</el-button>
            <el-button type="primary" :loading="logsLoading" @click="loadCallLogs(true)">刷新并提示</el-button>
          </div>
        </div>
      </template>
      <el-alert
        class="oauth-tip"
        type="info"
        show-icon
        :closable="false"
        title="这里展示真实 MCP 调用日志：下游通过 /mcp 调用 tools/call，或管理台通过内部代理调用工具时，后端都会写入日志。"
      />
      <el-row :gutter="12" class="log-summary">
        <el-col :span="8">
          <el-statistic title="总调用数" :value="callLogs.length" />
        </el-col>
        <el-col :span="8">
          <el-statistic title="成功调用" :value="successLogCount" />
        </el-col>
        <el-col :span="8">
          <el-statistic title="失败调用" :value="errorLogCount" />
        </el-col>
      </el-row>
      <el-empty v-if="!logsLoading && callLogs.length === 0" description="暂无 MCP 调用日志；请先从小龙虾或管理台调用一次工具" />
      <el-table v-else v-loading="logsLoading" :data="callLogs" class="table" border>
        <el-table-column prop="createdAt" label="调用时间" width="190">
          <template #default="scope">{{ formatDateTime(scope.row.createdAt) }}</template>
        </el-table-column>
        <el-table-column prop="toolName" label="工具名" min-width="180" show-overflow-tooltip />
        <el-table-column prop="upstreamId" label="上游 MCP" min-width="150" show-overflow-tooltip />
        <el-table-column prop="status" label="状态" width="100">
          <template #default="scope">
            <el-tag :type="scope.row.status === 'success' ? 'success' : 'danger'">
              {{ scope.row.status === 'success' ? '成功' : '失败' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="durationMs" label="耗时" width="100">
          <template #default="scope">{{ scope.row.durationMs }} ms</template>
        </el-table-column>
        <el-table-column prop="traceId" label="Trace ID" min-width="170" show-overflow-tooltip />
        <el-table-column label="详情" width="120">
          <template #default="scope">
            <el-button size="small" @click="showLogDetail(scope.row)">查看</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div v-if="selectedLog" class="authorize-box">
        <h3>日志详情</h3>
        <el-descriptions :column="1" border>
          <el-descriptions-item label="日志 ID">{{ selectedLog.id }}</el-descriptions-item>
          <el-descriptions-item label="Trace ID">{{ selectedLog.traceId }}</el-descriptions-item>
          <el-descriptions-item label="工具名">{{ selectedLog.toolName }}</el-descriptions-item>
          <el-descriptions-item label="上游 MCP">{{ selectedLog.upstreamId || '-' }}</el-descriptions-item>
          <el-descriptions-item label="调用状态">{{ selectedLog.status === 'success' ? '成功' : '失败' }}</el-descriptions-item>
          <el-descriptions-item label="耗时">{{ selectedLog.durationMs }} ms</el-descriptions-item>
          <el-descriptions-item label="错误信息">{{ selectedLog.errorMessage || '-' }}</el-descriptions-item>
        </el-descriptions>
        <h4>调用参数</h4>
        <pre class="json">{{ formatJSON(selectedLog.arguments || {}) }}</pre>
      </div>
    </el-card>

    <el-card v-if="activeSection === 'reportSync'" id="reportSync" class="card" shadow="never">
      <template #header>
        <div class="card-header-row">
          <span>报表自动同步</span>
          <div class="header-actions">
            <el-button
              :loading="reportSyncLoading && reportSyncRunningProvider === 'qianchuan'"
              :disabled="reportSyncLoading && reportSyncRunningProvider !== 'qianchuan'"
              type="primary"
              @click="runManualReportSync('qianchuan')"
            >同步巨量千川自定义报表</el-button>
            <el-button
              :loading="reportSyncLoading && reportSyncRunningProvider === 'ad'"
              :disabled="reportSyncLoading && reportSyncRunningProvider !== 'ad'"
              type="primary"
              @click="runManualReportSync('ad')"
            >同步巨量营销自定义报表</el-button>
            <el-button :loading="reportSyncDetailLoading" :disabled="reportSyncLoading" @click="loadReportSyncDetail()">刷新详情</el-button>
          </div>
        </div>
      </template>
      <el-alert
        class="oauth-tip"
        type="info"
        show-icon
        :closable="false"
        title="点击对应按钮后，系统会按所选平台 (巨量千川 / 巨量营销) 已授权的全部广告主，自动调用该平台下的报表接口完成同步，无需手工填写参数。"
      />

      <div class="authorize-box report-sync-log-box">
        <div class="report-sync-log-header">
          <div>
            <h3>本次同步实时日志</h3>
            <p>展示当前同步任务的创建、参数展开、接口调用、解析和入库明细。</p>
          </div>
          <el-tag :type="reportSyncLoading ? 'warning' : (reportSyncLogs.length ? 'success' : 'info')">
            {{ reportSyncLoading
              ? `同步中（${reportSyncRunningProvider === 'qianchuan' ? '巨量千川' : reportSyncRunningProvider === 'ad' ? '巨量营销' : '处理中'}）`
              : (reportSyncLogs.length ? '已完成/待查看' : '等待同步') }}
          </el-tag>
        </div>
        <div class="report-sync-log-list">
          <div v-if="reportSyncLogs.length === 0" class="report-sync-log-empty">点击“立即同步”后，这里会实时显示详细执行日志。</div>
          <div v-for="(item, index) in reportSyncLogs" :key="index" class="report-sync-log-item" :class="`is-${item.level || 'info'}`">
            <div class="report-sync-log-line">
              <span class="report-sync-log-time">{{ formatDateTime(item.time) }}</span>
              <el-tag size="small" :type="reportSyncLogTagType(item.level)">{{ item.level || 'info' }}</el-tag>
              <strong>{{ item.stage || 'sync' }}</strong>
              <span>{{ item.message || '-' }}</span>
            </div>
            <pre v-if="item.fields || item.error" class="report-sync-log-fields">{{ formatJSON(item.fields || { error: item.error }) }}</pre>
          </div>
        </div>
      </div>

      <div v-if="reportSyncResult" class="authorize-box">
        <h3>本次同步结果</h3>
        <el-descriptions :column="2" border>
          <el-descriptions-item label="任务 ID">{{ reportSyncResult.run?.id || reportSyncResult.summary?.run?.id || '-' }}</el-descriptions-item>
          <el-descriptions-item label="状态">{{ reportSyncResult.run?.status || reportSyncResult.summary?.run?.status || '-' }}</el-descriptions-item>
          <el-descriptions-item label="同步 Spec 数">{{ reportSyncResult.specCount ?? reportSyncResult.summary?.specCount ?? 0 }}</el-descriptions-item>
          <el-descriptions-item label="接口调用次数">{{ reportSyncResult.callCount ?? reportSyncResult.summary?.callCount ?? 0 }}</el-descriptions-item>
          <el-descriptions-item label="原始记录数">{{ reportSyncResult.recordCount ?? reportSyncResult.summary?.recordCount ?? 0 }}</el-descriptions-item>
          <el-descriptions-item label="结构化/关联写入数">{{ (reportSyncResult.relationCount ?? reportSyncResult.summary?.relationCount ?? 0) + ((reportSyncDetail?.structuredRows?.length) || 0) }}</el-descriptions-item>
        </el-descriptions>
        <div v-if="reportSyncResult.failedCalls?.length" class="report-sync-section">
          <h4>失败调用</h4>
          <pre class="json">{{ formatJSON(reportSyncResult.failedCalls) }}</pre>
        </div>
        <div class="report-sync-section">
          <h4>返回摘要</h4>
          <pre class="json">{{ formatJSON(reportSyncResult) }}</pre>
        </div>
      </div>

      <div v-if="reportSyncDetail" class="authorize-box">
        <h3>同步详情</h3>
        <el-descriptions :column="2" border>
          <el-descriptions-item label="任务 ID">{{ reportSyncDetail.run?.id || '-' }}</el-descriptions-item>
          <el-descriptions-item label="状态">{{ reportSyncDetail.run?.status || '-' }}</el-descriptions-item>
          <el-descriptions-item label="Scope">{{ reportSyncDetail.run?.scope || '-' }}</el-descriptions-item>
          <el-descriptions-item label="TriggeredBy">{{ reportSyncDetail.run?.triggeredBy || '-' }}</el-descriptions-item>
          <el-descriptions-item label="开始时间">{{ formatDateTime(reportSyncDetail.run?.startedAt) }}</el-descriptions-item>
          <el-descriptions-item label="结束时间">{{ formatDateTime(reportSyncDetail.run?.finishedAt) }}</el-descriptions-item>
          <el-descriptions-item label="原始记录数">{{ reportSyncDetail.records?.length || 0 }}</el-descriptions-item>
          <el-descriptions-item label="关联关系数">{{ reportSyncDetail.relations?.length || 0 }}</el-descriptions-item>
          <el-descriptions-item label="结构化表数">{{ reportSyncDetail.structuredTables?.length || 0 }}</el-descriptions-item>
          <el-descriptions-item label="结构化行数">{{ reportSyncDetail.structuredRows?.length || 0 }}</el-descriptions-item>
        </el-descriptions>

        <div v-if="reportSyncDetail.structuredTables?.length" class="report-sync-section">
          <h4>结构化表</h4>
          <el-table :data="reportSyncDetail.structuredTables" class="table" border>
            <el-table-column prop="provider" label="平台" min-width="140" />
            <el-table-column prop="tableName" label="表名" min-width="220" show-overflow-tooltip />
            <el-table-column prop="toolName" label="接口工具" min-width="220" show-overflow-tooltip />
            <el-table-column prop="docPath" label="文档路径" min-width="260" show-overflow-tooltip />
            <el-table-column prop="recordType" label="记录类型" min-width="120" />
          </el-table>
        </div>

        <div v-if="reportSyncDetail.structuredRows?.length" class="report-sync-section">
          <h4>结构化数据明细</h4>
          <el-table :data="reportSyncDetail.structuredRows" class="table" border max-height="420">
            <el-table-column prop="tableName" label="表名" min-width="220" show-overflow-tooltip />
            <el-table-column prop="primaryId" label="主键 ID" min-width="140" show-overflow-tooltip />
            <el-table-column prop="primaryName" label="名称" min-width="180" show-overflow-tooltip />
            <el-table-column prop="statTime" label="统计时间" min-width="160" show-overflow-tooltip />
            <el-table-column prop="status" label="状态" min-width="120" show-overflow-tooltip />
            <el-table-column prop="cost" label="消耗" min-width="120" />
            <el-table-column prop="impressions" label="曝光" min-width="120" />
            <el-table-column prop="clicks" label="点击" min-width="120" />
            <el-table-column prop="ctr" label="点击率" min-width="120" />
          </el-table>
        </div>

        <div v-if="reportSyncDetail.records?.length" class="report-sync-section">
          <h4>原始记录</h4>
          <el-table :data="reportSyncDetail.records" class="table" border max-height="320">
            <el-table-column prop="provider" label="平台" min-width="120" />
            <el-table-column prop="toolName" label="接口工具" min-width="220" show-overflow-tooltip />
            <el-table-column prop="recordType" label="记录类型" min-width="120" />
            <el-table-column prop="entityKey" label="实体 Key" min-width="180" show-overflow-tooltip />
            <el-table-column prop="parentEntityKey" label="父实体 Key" min-width="180" show-overflow-tooltip />
          </el-table>
        </div>

        <div v-if="reportSyncDetail.relations?.length" class="report-sync-section">
          <h4>关联关系</h4>
          <pre class="json">{{ formatJSON(reportSyncDetail.relations) }}</pre>
        </div>
        <div v-if="reportSyncDetail.summary" class="report-sync-section">
          <h4>任务摘要</h4>
          <pre class="json">{{ formatJSON(reportSyncDetail.summary) }}</pre>
        </div>
      </div>
    </el-card>

    <el-card v-if="activeSection === 'users'" id="users" class="card" shadow="never">
      <template #header>
        <div class="card-header-row">
          <span>用户管理</span>
          <div class="header-actions">
            <el-button @click="loadAdminUsers">刷新用户</el-button>
          </div>
        </div>
      </template>
      <el-alert class="oauth-tip" type="info" show-icon :closable="false" title="新增用户必须填写用户名、手机号、密码，邮箱为选填项；角色决定菜单与接口权限。" />
      <el-form label-width="110px" class="oauth-form management-form">
        <el-form-item label="用户名">
          <el-input v-model="userForm.username" placeholder="请输入账号名" />
        </el-form-item>
        <el-form-item label="手机号">
          <el-input v-model="userForm.phone" placeholder="请输入手机号" />
        </el-form-item>
        <el-form-item label="邮箱">
          <el-input v-model="userForm.email" placeholder="邮箱选填" />
        </el-form-item>
        <el-form-item label="登录密码">
          <el-input v-model="userForm.password" type="password" show-password placeholder="不少于 6 位" />
        </el-form-item>
        <el-form-item label="角色">
          <el-select v-model="userForm.roleId" placeholder="请选择角色" style="width: 100%">
            <el-option v-for="role in adminRoles" :key="role.id" :label="role.name" :value="role.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="启用状态">
          <el-switch v-model="userForm.enabled" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="adminUsersLoading" @click="createAdminUser">新增用户</el-button>
          <el-button @click="resetUserForm">清空</el-button>
        </el-form-item>
      </el-form>
      <el-table v-loading="adminUsersLoading" :data="adminUsers" class="table" border>
        <el-table-column prop="username" label="用户名" min-width="140" />
        <el-table-column prop="phone" label="手机号" min-width="140" />
        <el-table-column prop="email" label="邮箱" min-width="180" show-overflow-tooltip />
        <el-table-column prop="roleName" label="角色" min-width="140" />
        <el-table-column prop="enabled" label="状态" width="100">
          <template #default="scope">
            <el-tag :type="scope.row.enabled ? 'success' : 'danger'">{{ scope.row.enabled ? '启用' : '禁用' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="lastLoginAt" label="最近登录" min-width="180">
          <template #default="scope">{{ formatDateTime(scope.row.lastLoginAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="320">
          <template #default="scope">
            <el-button size="small" @click="toggleUserEnabled(scope.row)">{{ scope.row.enabled ? '禁用' : '启用' }}</el-button>
            <el-button size="small" @click="resetAdminUserPassword(scope.row)">重置密码</el-button>
            <el-button size="small" type="danger" @click="deleteAdminUser(scope.row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card v-if="activeSection === 'roles'" id="roles" class="card" shadow="never">
      <template #header>
        <div class="card-header-row">
          <span>角色管理</span>
          <div class="header-actions">
            <el-button @click="loadAdminRoles">刷新角色</el-button>
          </div>
        </div>
      </template>
      <el-alert class="oauth-tip" type="info" show-icon :closable="false" title="角色可配置菜单与接口访问权限；系统内置角色仅允许查看，不允许删除。" />
      <el-form label-width="110px" class="oauth-form management-form">
        <el-form-item label="角色名称">
          <el-input v-model="roleForm.name" placeholder="例如：运营管理员" />
        </el-form-item>
        <el-form-item label="角色说明">
          <el-input v-model="roleForm.description" placeholder="请输入角色说明" />
        </el-form-item>
        <el-form-item label="权限">
          <el-checkbox-group v-model="roleForm.permissions">
            <el-checkbox v-for="permission in permissionOptions" :key="permission.value" :label="permission.value">{{ permission.label }}</el-checkbox>
          </el-checkbox-group>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="adminRolesLoading" @click="createAdminRole">新增角色</el-button>
          <el-button @click="resetRoleForm">清空</el-button>
        </el-form-item>
      </el-form>
      <el-table v-loading="adminRolesLoading" :data="adminRoles" class="table" border>
        <el-table-column prop="name" label="角色名称" min-width="160" />
        <el-table-column prop="description" label="说明" min-width="220" show-overflow-tooltip />
        <el-table-column label="权限" min-width="320">
          <template #default="scope">
            <div class="permission-tags">
              <el-tag v-for="item in scope.row.permissions || []" :key="item" class="permission-tag" size="small">{{ permissionLabel(item) }}</el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="isSystem" label="类型" width="100">
          <template #default="scope">
            <el-tag :type="scope.row.isSystem ? 'warning' : 'info'">{{ scope.row.isSystem ? '内置' : '自定义' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="140">
          <template #default="scope">
            <el-button size="small" type="danger" :disabled="scope.row.isSystem" @click="deleteAdminRole(scope.row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
        </section>
      </section>
    </section>
  </main>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { ArrowDown, ChatDotRound, CircleCheckFilled, CircleCloseFilled, Coin, Connection, DataAnalysis, Grid, House, List, Loading, Lock, Right, Search, Setting, SwitchButton, Tickets, User, UserFilled } from '@element-plus/icons-vue'

const adminBase = resolveAPIBase(import.meta.env.VITE_ADMIN_API_BASE)
const mcpBase = resolveAPIBase(import.meta.env.VITE_MCP_API_BASE)
const adminKey = import.meta.env.VITE_ADMIN_API_KEY || 'admin-secret'
const mcpKey = import.meta.env.VITE_MCP_API_KEY || 'mcp-secret'
type AdminPermission = string

type MenuItem = {
  key: string
  label: string
  icon: any
  permission?: AdminPermission
}

type MenuGroup = {
  title: string
  items: MenuItem[]
}

type AdminUserInfo = {
  id?: string
  username?: string
  phone?: string
  role?: string
  permissions?: AdminPermission[]
}

const permissionOptions = [
  { value: '*', label: '全部权限' },
  { value: 'user:read', label: '查看用户' },
  { value: 'user:write', label: '管理用户' },
  { value: 'role:read', label: '查看角色' },
  { value: 'role:write', label: '管理角色' },
  { value: 'upstream:read', label: '查看上游 MCP' },
  { value: 'upstream:write', label: '管理上游 MCP' },
  { value: 'oauth:read', label: '查看 OAuth 配置' },
  { value: 'oauth:write', label: '管理 OAuth 配置' },
  { value: 'advertisers:read', label: '查看广告主' },
  { value: 'logs:read', label: '查看调用日志' },
  { value: 'tools:read', label: '查看工具列表' },
  { value: 'tools:sync', label: '同步工具' }
] satisfies Array<{ value: AdminPermission, label: string }>

const menuGroups: MenuGroup[] = [
  {
    title: '平台概览',
    items: [
      { key: 'dashboard', label: '数据看板', icon: DataAnalysis }
    ]
  },
  {
    title: '授权中心',
    items: [
      { key: 'authorize', label: '平台授权', icon: Connection, permission: 'oauth:read' },
      { key: 'authorizedAssets', label: '已授权店铺/广告主', icon: List, permission: 'advertisers:read' }
    ]
  },
  {
    title: '系统设置',
    items: [
      { key: 'platformSettings', label: '平台开发者配置', icon: Setting, permission: 'oauth:write' },
      { key: 'keyManagement', label: '密钥管理', icon: Lock }
    ]
  },
  {
    title: 'MCP 管理',
    items: [
      { key: 'upstreams', label: '上游 MCP', icon: Setting, permission: 'upstream:read' },
      { key: 'mcpTester', label: 'MCP 测试', icon: ChatDotRound, permission: 'tools:sync' },
      { key: 'logs', label: '调用日志', icon: Tickets, permission: 'logs:read' },
      { key: 'reportSync', label: '报表同步', icon: Grid, permission: 'tools:sync' }
    ]
  },
  {
    title: '系统管理',
    items: [
      { key: 'users', label: '用户管理', icon: User, permission: 'user:read' },
      { key: 'roles', label: '角色管理', icon: Lock, permission: 'role:read' }
    ]
  }
]
const authTokenStorageKey = 'mcp-platform-admin-jwt'
const authUserStorageKey = 'mcp-platform-admin-user'
const rememberedLoginStorageKey = 'mcp-platform-admin-remembered-login'

const authToken = ref(localStorage.getItem(authTokenStorageKey) || '')
const isLoggedIn = ref(Boolean(authToken.value))
const currentUser = ref<AdminUserInfo>(readStoredAdminUser())
const visibleMenuGroups = computed(() => menuGroups
  .map((group) => ({
    ...group,
    items: group.items.filter((item) => hasUIPermission(item.permission))
  }))
  .filter((group) => group.items.length > 0))
const menuItems = computed(() => visibleMenuGroups.value.flatMap((group) => group.items))
const activeSection = ref(menuItems.value[0]?.key || 'service')
const activeMenuTitle = computed(() => menuItems.value.find((item) => item.key === activeSection.value)?.label || 'MCP 管理平台')
const currentUserName = computed(() => currentUser.value.role || '管理员')
const currentUserAccount = computed(() => currentUser.value.username || 'admin')
const currentUserMeta = computed(() => currentUser.value.phone ? `${currentUser.value.phone} · ${currentUser.value.id || '-'}` : `账号：${currentUserAccount.value}`)
const loginLoading = ref(false)
const captchaCode = ref(generateCaptchaCode())
const captchaSvgUrl = computed(() => buildCaptchaDataUrl(captchaCode.value))
const loginForm = reactive({
  username: '',
  password: '',
  captchaInput: '',
  rememberMe: false
})

const upstreams = ref<any[]>([])
const upstreamsLoading = ref(false)
const upstreamsError = ref('')
const tools = ref<unknown[]>([])
const publishedTools = ref<any[]>([])
const credentials = ref<any[]>([])
const callLogs = ref<any[]>([])
const logsLoading = ref(false)
const selectedLog = ref<any | null>(null)
const reportSyncLoading = ref(false)
const reportSyncRunningProvider = ref<'' | 'ad' | 'qianchuan'>('')
const reportSyncDetailLoading = ref(false)
const reportSyncResult = ref<any | null>(null)
const reportSyncDetail = ref<any | null>(null)
const reportSyncLogs = ref<any[]>([])
const reportSyncDefaults = {
  mode: 'auto',
  scope: 'admin-report-sync',
  triggeredBy: 'admin-console-auto',
  limitPerSpec: 50,
  detailLimitPerSpec: 50
}
const adminUsers = ref<any[]>([])
const adminRoles = ref<any[]>([])
const adminUsersLoading = ref(false)
const adminRolesLoading = ref(false)
const userForm = reactive({
  username: '',
  phone: '',
  email: '',
  password: '',
  roleId: '',
  enabled: true
})
const roleForm = reactive({
  name: '',
  description: '',
  permissions: [] as AdminPermission[]
})
const toolsText = computed(() => (tools.value.length > 0 ? JSON.stringify(tools.value, null, 2) : ''))
const credentialsText = computed(() => JSON.stringify(credentials.value, null, 2))
const successLogCount = computed(() => callLogs.value.filter((item) => item.status === 'success').length)
const errorLogCount = computed(() => callLogs.value.filter((item) => item.status !== 'success').length)
const authorizationPlatformFilter = ref<'all' | 'ad' | 'qianchuan'>('all')
const platformOptions = [
  { value: 'ad', label: '巨量营销 AD' },
  { value: 'qianchuan', label: '巨量千川' }
] as const
const apiKeys = ref([
  { id: 'key_demo_1', name: '默认接入密钥', maskedKey: 'mkp_live_xxxx_xxxx_ab12', enabled: true, statusText: '启用', scope: '全部 MCP 工具调用', updatedAt: '2026-06-13 23:30:00' },
  { id: 'key_demo_2', name: '只读分析密钥', maskedKey: 'mkp_readonly_xxxx_9f8e', enabled: false, statusText: '禁用', scope: '只读查询/日志分析', updatedAt: '2026-06-12 10:12:00' }
])
const currentCredential = computed(() => credentials.value.find((item) => item.provider === oauthForm.provider))
const currentCallbackUrl = computed(() => `${window.location.origin}/oauth/oceanengine/${oauthForm.provider}/callback`)
const officialLoading = ref(false)
const officialResult = ref<unknown>(null)
const officialResultText = computed(() => (officialResult.value ? JSON.stringify(officialResult.value, null, 2) : ''))
const oauthLoading = ref(false)
const authorizeUrl = ref('')
const oauthResult = ref<unknown>(null)
const oauthResultText = computed(() => (oauthResult.value ? JSON.stringify(oauthResult.value, null, 2) : ''))
const oauthCallbackState = reactive({
  visible: false,
  status: 'loading' as 'loading' | 'success' | 'error',
  title: '正在处理授权回调',
  message: '请稍候，正在完成授权结果处理。',
  countdown: 2
})
const dashboardSuccessRate = computed(() => (callLogs.value.length ? ((successLogCount.value / callLogs.value.length) * 100).toFixed(1) : '0.0'))
const dashboardAverageDuration = computed(() => {
  if (callLogs.value.length === 0) {
    return 0
  }
  const total = callLogs.value.reduce((sum, item) => sum + Number(item.durationMs || 0), 0)
  return Math.round(total / callLogs.value.length)
})
const dashboardTopTools = computed(() => {
  const counter = new Map<string, number>()
  for (const log of callLogs.value) {
    const name = String(log?.toolName || '未命名接口')
    counter.set(name, (counter.get(name) || 0) + 1)
  }
  const max = Math.max(...Array.from(counter.values()), 0)
  return Array.from(counter.entries())
    .map(([name, count]) => ({
      name,
      count,
      percent: max > 0 ? Math.max(8, Math.round((count / max) * 100)) : 0
    }))
    .sort((a, b) => b.count - a.count)
    .slice(0, 6)
})
const dashboardTopToolName = computed(() => dashboardTopTools.value[0]?.name || '暂无数据')
const dashboardTopCallerIPs = computed(() => {
  const counter = new Map<string, number>()
  for (const log of callLogs.value) {
    const ip = String(log?.callerIp || '').trim()
    if (ip) {
      counter.set(ip, (counter.get(ip) || 0) + 1)
    }
  }
  const max = Math.max(...Array.from(counter.values()), 0)
  return Array.from(counter.entries())
    .map(([ip, count]) => ({
      ip,
      count,
      percent: max > 0 ? Math.max(8, Math.round((count / max) * 100)) : 0
    }))
    .sort((a, b) => b.count - a.count)
    .slice(0, 10)
})
const authorizedPlatformNamesText = computed(() => {
  const names = platformConnectionDetails.value.filter((item) => item.authorized).map((item) => item.label)
  return names.length > 0 ? names.join('、') : '暂无'
})
const filteredAuthorizedAdvertisers = computed(() => {
  if (authorizationPlatformFilter.value === 'all') {
    return authorizedAdvertisers.value
  }
  const targetLabel = authorizationPlatformFilter.value === 'qianchuan' ? '巨量千川' : '巨量营销 AD'
  return authorizedAdvertisers.value.filter((item) => item.providerLabel === targetLabel)
})
const serviceHealthCards = computed(() => [
  {
    key: 'admin',
    label: '管理端 API',
    description: adminBase || '当前使用同源地址',
    statusText: isLoggedIn.value ? '已连接' : '待登录',
    statusType: isLoggedIn.value ? 'success' : 'info'
  },
  {
    key: 'mcp',
    label: 'MCP 网关',
    description: mcpBase || '当前使用同源地址',
    statusText: upstreams.value.length > 0 ? '可用' : '待配置',
    statusType: upstreams.value.length > 0 ? 'success' : 'warning'
  },
  {
    key: 'oauth',
    label: '平台授权',
    description: '开发者配置与授权店铺/广告主',
    statusText: credentials.value.length > 0 ? '正常' : '待授权',
    statusType: credentials.value.length > 0 ? 'success' : 'warning'
  }
])

const officialForm = reactive({
  provider: 'ad',
  name: '巨量营销 AD 官方 MCP',
  apiKey: '',
  toolRange: '',
  enabled: true
})

const oauthForm = reactive({
  provider: 'ad',
  appId: '',
  secret: '',
  redirectUri: '',
  scope: '',
  materialAuth: '',
  authorizationBaseUrl: 'https://ad.oceanengine.com/openapi/audit/oauth.html',
  toolRange: '',
  authCode: '',
  allowUpdate: true,
  test: false,
  syncTools: true,
  saveCredential: true
})

const deepseekLoading = ref(false)
const deepseekResult = ref<any | null>(null)
const deepseekForm = reactive({
  apiKey: '',
  message: '',
  systemPrompt: '',
  maxToolCalls: 6,
  toolNames: [] as string[]
})

const officialMcpUrl = computed(() => {
  const apiKey = officialForm.apiKey.trim()
  const basePath = officialForm.provider === 'qianchuan'
    ? 'https://open.oceanengine.com/qianchuan/mcp'
    : 'https://open.oceanengine.com/ad/mcp'
  return apiKey ? `${basePath}?API_KEY=${encodeURIComponent(apiKey)}` : basePath
})

const authorizedAdvertisers = computed(() => buildAuthorizedAdvertisers(credentials.value))
const platformConnectionDetails = computed(() => {
  const items = [
    { key: 'ad', label: '巨量营销 AD' },
    { key: 'qianchuan', label: '巨量千川' }
  ]
  return items.map((item) => ({
    ...item,
    authorized: credentials.value.some((credential) => credential?.provider === item.key)
  }))
})
const connectedPlatformSummary = computed(() => {
  const connectedCount = platformConnectionDetails.value.filter((item) => item.authorized).length
  if (connectedCount === 0) {
    return '未连接'
  }
  if (connectedCount === platformConnectionDetails.value.length) {
    return '已连接 2/2'
  }
  return `已连接 ${connectedCount}/2`
})

function setActiveSection(key: string) {
  activeSection.value = key
}

function getOAuthCallbackContext() {
  if (typeof window === 'undefined') {
    return null
  }
  const match = window.location.pathname.match(/^\/oauth\/oceanengine\/([^/]+)\/callback\/?$/)
  if (!match) {
    return null
  }
  const provider = match[1]
  const params = new URLSearchParams(window.location.search)
  const authCode = params.get('auth_code') || params.get('code') || ''
  const error = params.get('error') || params.get('err_no') || ''
  const errorDescription = params.get('message') || params.get('error_description') || params.get('description') || ''
  return {
    provider,
    authCode: authCode.trim(),
    error: error.trim(),
    errorDescription: errorDescription.trim()
  }
}

function finishOAuthCallbackRedirect() {
  oauthCallbackState.countdown = 2
  const intervalId = window.setInterval(() => {
    if (oauthCallbackState.countdown <= 1) {
      window.clearInterval(intervalId)
      return
    }
    oauthCallbackState.countdown -= 1
  }, 1000)
  window.setTimeout(() => {
    window.clearInterval(intervalId)
    oauthCallbackState.visible = false
    activeSection.value = 'authorize'
    window.history.replaceState({}, document.title, '/')
  }, 2000)
}

async function handleOAuthCallback() {
  const callback = getOAuthCallbackContext()
  if (!callback) {
    return false
  }
  oauthCallbackState.visible = true
  oauthCallbackState.status = 'loading'
  oauthCallbackState.title = '正在处理授权回调'
  oauthCallbackState.message = '请稍候，正在完成授权结果处理。'
  oauthCallbackState.countdown = 2

  if (!isLoggedIn.value) {
    oauthCallbackState.status = 'error'
    oauthCallbackState.title = '授权结果已返回'
    oauthCallbackState.message = '当前登录状态已失效，请重新登录后再进入授权中心查看结果。'
    finishOAuthCallbackRedirect()
    return true
  }

  oauthForm.provider = callback.provider === 'qianchuan' ? 'qianchuan' : 'ad'
  activeSection.value = 'authorize'

  if (callback.error) {
    oauthCallbackState.status = 'error'
    oauthCallbackState.title = '授权失败'
    oauthCallbackState.message = callback.errorDescription || callback.error || '平台返回了授权失败信息。'
    finishOAuthCallbackRedirect()
    return true
  }

  if (!callback.authCode) {
    oauthCallbackState.status = 'error'
    oauthCallbackState.title = '授权失败'
    oauthCallbackState.message = '回调地址中未获取到 auth_code，无法继续处理授权。'
    finishOAuthCallbackRedirect()
    return true
  }

  oauthForm.authCode = callback.authCode
  try {
    await loadCredentials()
    applySavedConfig(false)
    await exchangeAndRegister(true)
    oauthCallbackState.status = 'success'
    oauthCallbackState.title = '授权成功'
    oauthCallbackState.message = '授权结果已保存，并已完成 Token 换取与自动注册。'
  } catch (error) {
    oauthCallbackState.status = 'error'
    oauthCallbackState.title = '授权失败'
    oauthCallbackState.message = getErrorMessage(error)
  }
  finishOAuthCallbackRedirect()
  return true
}

function addMockApiKey() {
  const index = apiKeys.value.length + 1
  apiKeys.value.unshift({
    id: `key_demo_${index}`,
    name: `新建密钥 ${index}`,
    maskedKey: `mkp_new_xxxx_${String(Date.now()).slice(-6)}`,
    enabled: true,
    statusText: '启用',
    scope: '待后端接入后配置真实权限范围',
    updatedAt: formatDateTime(new Date().toISOString())
  })
  ElMessage.success('已新增前端占位密钥')
}

function applyOfficialDefaults() {
  officialForm.name = officialForm.provider === 'qianchuan' ? '巨量千川 官方 MCP' : '巨量营销 AD 官方 MCP'
}

function buildAuthorizedAdvertisers(items: any[]) {
  return items.flatMap((credential) => {
    const providerLabel = credential?.provider === 'qianchuan' ? '巨量千川' : '巨量营销 AD'
    const advertiserIds = Array.isArray(credential?.advertiserIds) ? credential.advertiserIds : []
    const authorizedInfo = parseAuthorizedInfo(credential?.authorizedInfoJson)
    const infoRows = extractAuthorizedAdvertiserRows(authorizedInfo)
    const rowMap = new Map<string, any>()

    for (const advertiserId of advertiserIds) {
      const key = String(advertiserId)
      rowMap.set(key, {
        providerLabel,
        advertiserId: key,
        advertiserName: '',
        accountRole: '',
        appId: credential?.appId || '-',
        credentialId: credential?.id || '-'
      })
    }

    for (const item of infoRows) {
      const key = String(item.advertiserId || item.accountId || item.id || '')
      if (!key) {
        continue
      }
      const current = rowMap.get(key) || {
        providerLabel,
        advertiserId: key,
        advertiserName: '',
        accountRole: '',
        appId: credential?.appId || '-',
        credentialId: credential?.id || '-'
      }
      current.advertiserName = item.advertiserName || item.name || item.accountName || current.advertiserName
      current.accountRole = item.role || item.accountRole || item.authRole || current.accountRole
      rowMap.set(key, current)
    }

    return Array.from(rowMap.values())
  })
}

function parseAuthorizedInfo(value: unknown) {
  if (!value || typeof value !== 'string') {
    return null
  }
  try {
    return JSON.parse(value)
  } catch {
    return null
  }
}

function extractAuthorizedAdvertiserRows(payload: any): any[] {
  if (!payload) {
    return []
  }
  if (Array.isArray(payload)) {
    return payload.flatMap((item) => extractAuthorizedAdvertiserRows(item))
  }
  if (typeof payload !== 'object') {
    return []
  }

  const directKeys = ['list', 'records', 'data', 'advertisers', 'authorized_advertisers', 'account_list']
  for (const key of directKeys) {
    if (Array.isArray(payload[key])) {
      return payload[key]
    }
  }

  if (payload.data && typeof payload.data === 'object') {
    for (const key of directKeys) {
      if (Array.isArray(payload.data[key])) {
        return payload.data[key]
      }
    }
  }

  const hasAdvertiserIdentity = payload.advertiser_id || payload.advertiserId || payload.account_id || payload.id
  return hasAdvertiserIdentity ? [payload] : []
}

function normalizeAPIBase(value?: string) {
  const base = (value || '').trim()
  if (!base || base === '/') {
    return ''
  }
  return base.replace(/\/$/, '')
}

function resolveAPIBase(value?: string) {
  const normalized = normalizeAPIBase(value)
  if (normalized) {
    return normalized
  }
  if (typeof window === 'undefined') {
    return ''
  }
  const { protocol, hostname, port } = window.location
  if (port === '5173' || port === '4173') {
    return `${protocol}//${hostname}:8080`
  }
  return ''
}

async function login() {
  if (!loginForm.username.trim() || !loginForm.password.trim()) {
    ElMessage.warning('请输入用户名和密码')
    return
  }
  if (!loginForm.captchaInput.trim()) {
    ElMessage.warning('请输入图形验证码')
    return
  }
  if (loginForm.captchaInput.trim().toUpperCase() !== captchaCode.value) {
    ElMessage.error('图形验证码不正确')
    loginForm.captchaInput = ''
    refreshCaptcha()
    return
  }
  loginLoading.value = true
  try {
    const res = await fetch(`${adminBase}/auth/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: loginForm.username.trim(), password: loginForm.password, rememberMe: loginForm.rememberMe })
    })
    const data = await readJSONResponse(res)
    authToken.value = data.token
    currentUser.value = data.user || {}
    localStorage.setItem(authTokenStorageKey, data.token)
    localStorage.setItem(authUserStorageKey, JSON.stringify(currentUser.value))
    if (loginForm.rememberMe) {
      persistRememberedLogin(loginForm.username.trim(), loginForm.password)
    } else {
      clearRememberedLogin()
    }
    isLoggedIn.value = true
    loginForm.captchaInput = ''
    refreshCaptcha()
    ElMessage.success('登录成功')
    void bootstrapAdminData()
  } catch (error) {
    loginForm.captchaInput = ''
    refreshCaptcha()
    ElMessage.error(getErrorMessage(error))
  } finally {
    loginLoading.value = false
  }
}

function logout(showMessage = false) {
  localStorage.removeItem(authTokenStorageKey)
  localStorage.removeItem(authUserStorageKey)
  authToken.value = ''
  currentUser.value = {}
  isLoggedIn.value = false
  loginForm.password = ''
  upstreams.value = []
  credentials.value = []
  tools.value = []
  publishedTools.value = []
  deepseekResult.value = null
  callLogs.value = []
  adminUsers.value = []
  adminRoles.value = []
  selectedLog.value = null
  if (showMessage) {
    ElMessage.success('已退出登录')
  }
}

async function saveOfficialUpstream() {
  if (!officialForm.apiKey.trim()) {
    ElMessage.warning('请输入官方 MCP API Key')
    return
  }
  officialLoading.value = true
  try {
    const providerType = officialForm.provider === 'qianchuan' ? 'oceanengine_qianchuan' : 'oceanengine_ad'
    const namespace = officialForm.provider === 'qianchuan' ? 'qianchuan' : 'ad'
    const res = await fetch(`${adminBase}/admin/upstream-mcps`, {
      method: 'POST',
      headers: adminHeaders(),
      body: JSON.stringify({
        name: officialForm.name.trim() || (officialForm.provider === 'qianchuan' ? '巨量千川 官方 MCP' : '巨量营销 AD 官方 MCP'),
        providerType,
        namespace,
        baseUrl: officialMcpUrl.value,
        authType: 'none',
        toolRange: officialForm.toolRange.trim(),
        enabled: officialForm.enabled
      })
    })
    officialResult.value = await readJSONResponse(res)
    await loadUpstreams()
    ElMessage.success('已保存方式1官方 MCP 接入')
    activeSection.value = 'upstreams'
  } catch (error) {
    ElMessage.error(getErrorMessage(error))
  } finally {
    officialLoading.value = false
  }
}

async function bootstrapAdminData() {
  await Promise.allSettled([loadUpstreams(), loadCredentials(), loadCallLogs(), loadAdminRoles(), loadAdminUsers(), loadAllPublishedTools()])
}

async function loadAllPublishedTools() {
  const items: any[] = []
  for (const upstream of upstreams.value) {
    try {
      const res = await fetch(`${adminBase}/admin/upstream-mcps/${upstream.id}/tools`, {
        headers: authHeaders()
      })
      const upstreamTools = await readJSONResponse(res)
      if (Array.isArray(upstreamTools)) {
        items.push(...upstreamTools)
      }
    } catch {
      continue
    }
  }
  publishedTools.value = items
  if (deepseekForm.toolNames.length === 0) {
    deepseekForm.toolNames = items.map((item) => item.name)
  }
}

function fillDeepSeekDemoPrompt() {
  deepseekForm.message = '请根据我的问题选择最合适的 MCP 工具进行调用，并根据工具返回结果给出中文总结。'
  if (publishedTools.value.length > 0 && deepseekForm.toolNames.length === 0) {
    deepseekForm.toolNames = publishedTools.value.slice(0, 8).map((item) => item.name)
  }
}

function clearDeepSeekResult() {
  deepseekResult.value = null
}

async function runDeepSeekMCPTest() {
  if (!deepseekForm.message.trim()) {
    ElMessage.warning('请输入测试问题')
    return
  }
  deepseekLoading.value = true
  try {
    const res = await fetch(`${adminBase}/admin/deepseek/chat`, {
      method: 'POST',
      headers: adminHeaders(),
      body: JSON.stringify({
        apiKey: deepseekForm.apiKey.trim(),
        message: deepseekForm.message.trim(),
        systemPrompt: deepseekForm.systemPrompt.trim(),
        maxToolCalls: Number(deepseekForm.maxToolCalls || 6),
        toolNames: deepseekForm.toolNames
      })
    })
    deepseekResult.value = await readJSONResponse(res)
    ElMessage.success('DeepSeek MCP 测试完成')
    await loadCallLogs()
  } catch (error) {
    ElMessage.error(`DeepSeek 测试失败：${getErrorMessage(error)}`)
  } finally {
    deepseekLoading.value = false
  }
}

async function runManualReportSync(provider: 'ad' | 'qianchuan') {
  if (reportSyncLoading.value) {
    return
  }
  const providerLabel = provider === 'qianchuan' ? '巨量千川' : '巨量营销'
  reportSyncLoading.value = true
  reportSyncRunningProvider.value = provider
  reportSyncResult.value = null
  reportSyncDetail.value = null
  reportSyncLogs.value = []
  try {
    const res = await fetch(`${adminBase}/admin/report-sync/run/stream`, {
      method: 'POST',
      headers: adminHeaders(),
      body: JSON.stringify({
        mode: reportSyncDefaults.mode,
        scope: reportSyncDefaults.scope,
        triggeredBy: reportSyncDefaults.triggeredBy,
        provider,
        limitPerSpec: reportSyncDefaults.limitPerSpec,
        detailLimitPerSpec: reportSyncDefaults.detailLimitPerSpec,
        commonArgs: {},
        toolArgs: {}
      })
    })
    if (!res.ok || !res.body) {
      reportSyncResult.value = await readJSONResponse(res)
      throw new Error(reportSyncResult.value?.error || `${providerLabel}报表同步流式响应不可用`)
    }
    await readReportSyncStream(res.body)
    const runId = reportSyncResult.value?.run?.id || reportSyncResult.value?.summary?.run?.id
    if (runId) {
      await loadReportSyncDetail(runId)
    }
    ElMessage.success(`${providerLabel}报表同步已执行完成`)
  } catch (error) {
    ElMessage.error(`${providerLabel}报表同步失败：${getErrorMessage(error)}`)
  } finally {
    reportSyncLoading.value = false
    reportSyncRunningProvider.value = ''
  }
}

async function readReportSyncStream(body: ReadableStream<Uint8Array>) {
  const reader = body.getReader()
  const decoder = new TextDecoder('utf-8')
  let buffer = ''
  while (true) {
    const { value, done } = await reader.read()
    if (done) {
      break
    }
    buffer += decoder.decode(value, { stream: true })
    const lines = buffer.split('\n')
    buffer = lines.pop() || ''
    for (const line of lines) {
      handleReportSyncStreamLine(line)
    }
  }
  buffer += decoder.decode()
  if (buffer.trim()) {
    handleReportSyncStreamLine(buffer)
  }
}

function handleReportSyncStreamLine(line: string) {
  const text = line.trim()
  if (!text) {
    return
  }
  const event = JSON.parse(text)
  if (event.type === 'result' || event.type === 'error') {
    if (event.result) {
      reportSyncResult.value = event.result
    }
    reportSyncLogs.value.push(event)
    if (event.type === 'error') {
      throw new Error(event.error || event.message || '报表同步失败')
    }
    return
  }
  reportSyncLogs.value.push(event)
}

function reportSyncLogTagType(level?: string) {
  switch ((level || '').toLowerCase()) {
    case 'error':
      return 'danger'
    case 'warn':
    case 'warning':
      return 'warning'
    case 'info':
      return 'primary'
    default:
      return 'info'
  }
}

async function loadReportSyncDetail(runID?: string) {
  const id = String(runID || reportSyncResult.value?.run?.id || reportSyncResult.value?.summary?.run?.id || '').trim()
  if (!id) {
    ElMessage.warning('暂无可查看的同步任务 ID')
    return
  }
  reportSyncDetailLoading.value = true
  try {
    const res = await fetch(`${adminBase}/admin/report-sync/runs/${encodeURIComponent(id)}`, {
      headers: authHeaders()
    })
    reportSyncDetail.value = await readJSONResponse(res)
  } catch (error) {
    ElMessage.error(`同步详情加载失败：${getErrorMessage(error)}`)
  } finally {
    reportSyncDetailLoading.value = false
  }
}

async function loadUpstreams() {
  upstreamsLoading.value = true
  upstreamsError.value = ''
  try {
    const res = await fetch(`${adminBase}/admin/upstream-mcps`, {
      headers: authHeaders()
    })
    upstreams.value = await readJSONResponse(res)
  } catch (error) {
    upstreams.value = []
    upstreamsError.value = getErrorMessage(error)
    ElMessage.error(`MCP 列表刷新失败：${upstreamsError.value}`)
  } finally {
    upstreamsLoading.value = false
  }
}

async function syncTools(upstream: any) {
  try {
    const res = await fetch(`${adminBase}/admin/upstream-mcps/${upstream.id}/sync-tools`, {
      method: 'POST',
      headers: adminHeaders()
    })
    tools.value = await readJSONResponse(res)
    ElMessage.success(`已同步 ${tools.value.length} 个工具`)
  } catch (error) {
    ElMessage.error(getErrorMessage(error))
  }
}

async function loadTools(upstream: any) {
  try {
    const res = await fetch(`${adminBase}/admin/upstream-mcps/${upstream.id}/tools`, {
      headers: authHeaders()
    })
    tools.value = await readJSONResponse(res)
  } catch (error) {
    ElMessage.error(getErrorMessage(error))
  }
}

async function loadCredentials() {
  const res = await fetch(`${adminBase}/admin/oceanengine/oauth/credentials`, {
    headers: authHeaders()
  })
  credentials.value = await readJSONResponse(res)
  applySavedConfig(false)
}

async function loadCallLogs(showMessage = false) {
  logsLoading.value = true
  try {
    const res = await fetch(`${adminBase}/admin/call-logs`, {
      headers: authHeaders()
    })
    callLogs.value = await readJSONResponse(res)
    if (showMessage) {
      ElMessage.success(`已加载 ${callLogs.value.length} 条 MCP 调用日志`)
    }
  } catch (error) {
    ElMessage.error(`调用日志加载失败：${getErrorMessage(error)}`)
  } finally {
    logsLoading.value = false
  }
}

function showLogDetail(log: any) {
  selectedLog.value = log
}

function formatDateTime(value: string) {
  if (!value) {
    return '-'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return date.toLocaleString('zh-CN', { hour12: false })
}

function formatJSON(value: unknown) {
  return JSON.stringify(value, null, 2)
}

async function saveAppConfig() {
  if (!oauthForm.appId.trim() || !oauthForm.secret.trim()) {
    ElMessage.warning('首次保存配置必须填写 APP ID 和 APP Secret')
    return
  }
  oauthLoading.value = true
  try {
    const res = await fetch(`${adminBase}/admin/oceanengine/oauth/credentials`, {
      method: 'POST',
      headers: adminHeaders(),
      body: JSON.stringify({
        provider: oauthForm.provider,
        appId: oauthForm.appId,
        secret: oauthForm.secret,
        redirectUri: oauthForm.redirectUri || currentCallbackUrl.value,
        scope: oauthForm.scope,
        materialAuth: oauthForm.materialAuth,
        authorizationBaseUrl: oauthForm.authorizationBaseUrl,
        toolRange: oauthForm.toolRange
      })
    })
    const saved = await readJSONResponse(res)
    await loadCredentials()
    oauthResult.value = saved
    ElMessage.success('当前平台 APP 配置已保存到数据库')
  } catch (error) {
    ElMessage.error(getErrorMessage(error))
  } finally {
    oauthLoading.value = false
  }
}

function applySavedConfig(showMessage = true) {
  const saved = currentCredential.value
  if (!saved) {
    if (showMessage) {
      ElMessage.info('当前平台暂无已保存配置')
    }
    return
  }
  oauthForm.appId = saved.appId || oauthForm.appId
  oauthForm.secret = saved.secret || oauthForm.secret
  oauthForm.redirectUri = saved.redirectUri || oauthForm.redirectUri
  oauthForm.scope = saved.scope || oauthForm.scope
  oauthForm.materialAuth = saved.materialAuth || oauthForm.materialAuth
  oauthForm.authorizationBaseUrl = saved.authorizationBaseUrl || oauthForm.authorizationBaseUrl
  oauthForm.toolRange = saved.toolRange || oauthForm.toolRange
  if (showMessage) {
    ElMessage.success('已载入当前平台保存的 APP 配置')
  }
}

async function refreshTokensNow() {
  try {
    const res = await fetch(`${adminBase}/admin/oceanengine/oauth/refresh-now`, {
      method: 'POST',
      headers: adminHeaders()
    })
    credentials.value = await readJSONResponse(res)
    await loadUpstreams()
    ElMessage.success('已触发 Token 刷新检查')
  } catch (error) {
    ElMessage.error(getErrorMessage(error))
  }
}

async function generateAuthorizeUrl() {
  applySavedConfig(false)
  if (!oauthForm.appId.trim()) {
    ElMessage.warning('请先填写或保存当前平台 APP ID')
    return
  }
  oauthLoading.value = true
  try {
    const res = await fetch(`${adminBase}/admin/oceanengine/oauth/authorize-url`, {
      method: 'POST',
      headers: adminHeaders(),
      body: JSON.stringify({
        appId: oauthForm.appId,
        provider: oauthForm.provider,
        secret: oauthForm.secret,
        redirectUri: oauthForm.redirectUri || currentCallbackUrl.value,
        scope: oauthForm.scope,
        materialAuth: oauthForm.materialAuth,
        authorizationBaseUrl: oauthForm.authorizationBaseUrl,
        toolRange: oauthForm.toolRange,
        saveCredential: oauthForm.saveCredential
      })
    })
    const data = await readJSONResponse(res)
    authorizeUrl.value = data.authorizeUrl
    ElMessage.success('授权链接已生成')
  } catch (error) {
    ElMessage.error(getErrorMessage(error))
  } finally {
    oauthLoading.value = false
  }
}

async function exchangeAndRegister(silent = false) {
  applySavedConfig(false)
  if (!oauthForm.appId.trim() || !oauthForm.secret.trim() || !oauthForm.authCode.trim()) {
    const message = '请填写或保存 APP ID / APP 密钥，并填写 auth_code'
    if (!silent) {
      ElMessage.warning(message)
      return
    }
    throw new Error(message)
  }
  oauthLoading.value = true
  try {
    const res = await fetch(`${adminBase}/admin/oceanengine/oauth/exchange-register`, {
      method: 'POST',
      headers: adminHeaders(),
      body: JSON.stringify({
        provider: oauthForm.provider,
        appId: oauthForm.appId,
        secret: oauthForm.secret,
        authCode: oauthForm.authCode,
        toolRange: oauthForm.toolRange,
        allowUpdate: oauthForm.allowUpdate,
        test: oauthForm.test,
        syncTools: oauthForm.syncTools
      })
    })
    oauthResult.value = await readJSONResponse(res)
    await loadUpstreams()
    await loadCredentials()
    if (!silent) {
      ElMessage.success('已完成 Token 换取和 MCP 自动注册')
    }
    return oauthResult.value
  } catch (error) {
    if (!silent) {
      ElMessage.error(getErrorMessage(error))
      return
    }
    throw error
  } finally {
    oauthLoading.value = false
  }
}

function openAuthorizeUrl() {
  if (authorizeUrl.value) {
    window.open(authorizeUrl.value, '_blank')
  }
}

async function copyAuthorizeUrl() {
  await navigator.clipboard.writeText(authorizeUrl.value)
  ElMessage.success('已复制授权链接')
}

async function loadAdminUsers() {
  adminUsersLoading.value = true
  try {
    const res = await fetch(`${adminBase}/admin/users`, { headers: authHeaders() })
    adminUsers.value = await readJSONResponse(res)
  } catch (error) {
    ElMessage.error(`用户列表加载失败：${getErrorMessage(error)}`)
  } finally {
    adminUsersLoading.value = false
  }
}

async function loadAdminRoles() {
  adminRolesLoading.value = true
  try {
    const res = await fetch(`${adminBase}/admin/roles`, { headers: authHeaders() })
    adminRoles.value = await readJSONResponse(res)
    if (!userForm.roleId && adminRoles.value.length > 0) {
      userForm.roleId = adminRoles.value[0].id
    }
  } catch (error) {
    ElMessage.error(`角色列表加载失败：${getErrorMessage(error)}`)
  } finally {
    adminRolesLoading.value = false
  }
}

async function createAdminUser() {
  if (!userForm.username.trim() || !userForm.phone.trim() || !userForm.password.trim() || !userForm.roleId) {
    ElMessage.warning('请完整填写用户名、手机号、密码和角色')
    return
  }
  adminUsersLoading.value = true
  try {
    const res = await fetch(`${adminBase}/admin/users`, {
      method: 'POST',
      headers: adminHeaders(),
      body: JSON.stringify(userForm)
    })
    await readJSONResponse(res)
    ElMessage.success('用户已创建')
    resetUserForm()
    await loadAdminUsers()
  } catch (error) {
    ElMessage.error(getErrorMessage(error))
  } finally {
    adminUsersLoading.value = false
  }
}

async function toggleUserEnabled(user: any) {
  try {
    const res = await fetch(`${adminBase}/admin/users/${user.id}`, {
      method: 'PATCH',
      headers: adminHeaders(),
      body: JSON.stringify({
        username: user.username,
        phone: user.phone,
        email: user.email,
        roleId: user.roleId,
        enabled: !user.enabled
      })
    })
    await readJSONResponse(res)
    ElMessage.success(user.enabled ? '用户已禁用' : '用户已启用')
    await loadAdminUsers()
  } catch (error) {
    ElMessage.error(getErrorMessage(error))
  }
}

async function resetAdminUserPassword(user: any) {
  const password = window.prompt(`请输入 ${user.username} 的新密码（至少 6 位）`)
  if (!password) {
    return
  }
  try {
    const res = await fetch(`${adminBase}/admin/users/${user.id}/reset-password`, {
      method: 'POST',
      headers: adminHeaders(),
      body: JSON.stringify({ password })
    })
    await readJSONResponse(res)
    ElMessage.success('密码已重置')
  } catch (error) {
    ElMessage.error(getErrorMessage(error))
  }
}

async function deleteAdminUser(user: any) {
  if (!window.confirm(`确认删除用户 ${user.username} 吗？`)) {
    return
  }
  try {
    const res = await fetch(`${adminBase}/admin/users/${user.id}`, {
      method: 'DELETE',
      headers: authHeaders()
    })
    await readJSONResponse(res)
    ElMessage.success('用户已删除')
    await loadAdminUsers()
  } catch (error) {
    ElMessage.error(getErrorMessage(error))
  }
}

async function createAdminRole() {
  if (!roleForm.name.trim()) {
    ElMessage.warning('请输入角色名称')
    return
  }
  adminRolesLoading.value = true
  try {
    const res = await fetch(`${adminBase}/admin/roles`, {
      method: 'POST',
      headers: adminHeaders(),
      body: JSON.stringify({
        name: roleForm.name,
        description: roleForm.description,
        permissions: roleForm.permissions
      })
    })
    await readJSONResponse(res)
    ElMessage.success('角色已创建')
    resetRoleForm()
    await loadAdminRoles()
  } catch (error) {
    ElMessage.error(getErrorMessage(error))
  } finally {
    adminRolesLoading.value = false
  }
}

async function deleteAdminRole(role: any) {
  if (!window.confirm(`确认删除角色 ${role.name} 吗？`)) {
    return
  }
  try {
    const res = await fetch(`${adminBase}/admin/roles/${role.id}`, {
      method: 'DELETE',
      headers: authHeaders()
    })
    await readJSONResponse(res)
    ElMessage.success('角色已删除')
    await loadAdminRoles()
  } catch (error) {
    ElMessage.error(getErrorMessage(error))
  }
}

function parseJSONText(text: string, label: string) {
  const raw = String(text || '').trim()
  if (!raw) {
    return {}
  }
  try {
    const parsed = JSON.parse(raw)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      throw new Error(`${label} 必须是 JSON 对象`)
    }
    return parsed
  } catch (error) {
    throw new Error(error instanceof Error && error.message ? error.message : `${label} 格式不正确`)
  }
}

function resetUserForm() {
  userForm.username = ''
  userForm.phone = ''
  userForm.email = ''
  userForm.password = ''
  userForm.roleId = adminRoles.value[0]?.id || ''
  userForm.enabled = true
}

function resetRoleForm() {
  roleForm.name = ''
  roleForm.description = ''
  roleForm.permissions = []
}

function readStoredAdminUser(): AdminUserInfo {
  try {
    const raw = localStorage.getItem(authUserStorageKey)
    return raw ? JSON.parse(raw) : {}
  } catch {
    return {}
  }
}

function restoreRememberedLogin() {
  try {
    const raw = localStorage.getItem(rememberedLoginStorageKey)
    if (!raw) {
      return
    }
    const data = JSON.parse(raw) as { username?: string, password?: string, expiresAt?: number }
    if (!data?.username || !data?.password || !data?.expiresAt || data.expiresAt < Date.now()) {
      clearRememberedLogin()
      return
    }
    loginForm.username = data.username
    loginForm.password = data.password
    loginForm.rememberMe = true
  } catch {
    clearRememberedLogin()
  }
}

function persistRememberedLogin(username: string, password: string) {
  localStorage.setItem(rememberedLoginStorageKey, JSON.stringify({
    username,
    password,
    expiresAt: Date.now() + 10 * 24 * 60 * 60 * 1000
  }))
}

function clearRememberedLogin() {
  localStorage.removeItem(rememberedLoginStorageKey)
}

function generateCaptchaCode() {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'
  return Array.from({ length: 4 }, () => chars[Math.floor(Math.random() * chars.length)]).join('')
}

function refreshCaptcha() {
  captchaCode.value = generateCaptchaCode()
}

function buildCaptchaDataUrl(code: string) {
  const chars = code.split('')
  const colors = ['#1d4ed8', '#7c3aed', '#0f766e', '#b45309']
  const texts = chars.map((char, index) => `<text x="${18 + index * 22}" y="28" font-size="20" font-weight="700" fill="${colors[index % colors.length]}" transform="rotate(${index % 2 === 0 ? -8 : 8} ${18 + index * 22} 28)">${char}</text>`).join('')
  const lines = ['10,10 110,12', '6,34 112,32', '12,22 100,24']
    .map((line, index) => `<line x1="${line.split(' ')[0].split(',')[0]}" y1="${line.split(' ')[0].split(',')[1]}" x2="${line.split(' ')[1].split(',')[0]}" y2="${line.split(' ')[1].split(',')[1]}" stroke="${colors[index % colors.length]}" stroke-width="1" opacity="0.35" />`)
    .join('')
  const dots = Array.from({ length: 18 }, (_, index) => {
    const x = 8 + (index * 11) % 108
    const y = 8 + (index * 7) % 28
    return `<circle cx="${x}" cy="${y}" r="1" fill="#94a3b8" opacity="0.45" />`
  }).join('')
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40" viewBox="0 0 120 40"><rect width="120" height="40" rx="6" fill="#f8fbff" stroke="#dbe4ef" />${lines}${dots}${texts}</svg>`
  return `data:image/svg+xml;charset=UTF-8,${encodeURIComponent(svg)}`
}

function hasUIPermission(permission?: AdminPermission) {
  if (!permission) {
    return true
  }
  const all = currentUser.value.permissions || []
  return all.includes('*') || all.includes(permission)
}

function permissionLabel(permission: AdminPermission) {
  return permissionOptions.find((item) => item.value === permission)?.label || permission
}

function authHeaders() {
  return authToken.value ? { Authorization: `Bearer ${authToken.value}` } : { 'X-API-Key': adminKey }
}

function adminHeaders() {
  return { 'Content-Type': 'application/json', ...authHeaders() }
}

watch(() => officialForm.provider, () => {
  applyOfficialDefaults()
})

watch(() => oauthForm.provider, () => {
  applySavedConfig(false)
})

watch(menuItems, (items) => {
  if (items.length === 0) {
    activeSection.value = 'dashboard'
    return
  }
  if (!items.some((item) => item.key === activeSection.value)) {
    activeSection.value = items[0].key
  }
}, { immediate: true })

onMounted(async () => {
  restoreRememberedLogin()
  if (isLoggedIn.value) {
    await bootstrapAdminData()
  }
  await handleOAuthCallback()
})

async function readJSONResponse(res: Response) {
  const text = await res.text()
  let data: any = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = text
    }
  }
  if (!res.ok) {
    if (res.status === 401) {
      logout(false)
    }
    const message = typeof data === 'string' ? data : data?.error
    throw new Error(toFriendlyErrorMessage(message, res.status, res.statusText))
  }
  if (typeof data === 'string') {
    throw new Error(toFriendlyErrorMessage(data, res.status, res.statusText))
  }
  return data
}

function getErrorMessage(error: unknown) {
  return toFriendlyErrorMessage(error instanceof Error ? error.message : String(error))
}

function toFriendlyErrorMessage(message?: string, status?: number, statusText?: string) {
  const raw = String(message || '').trim()
  if (raw) {
    const lower = raw.toLowerCase()
    const exactMap: Record<string, string> = {
      unauthorized: '登录状态无效或接口密钥错误，请重新登录',
      forbidden: '没有权限访问该资源',
      'not found': '请求的资源不存在',
      'method not allowed': '请求方法不允许',
      'invalid username or password': '用户名或密码错误',
      'missing bearer token': '缺少登录凭证，请重新登录',
      'token expired': '登录已过期，请重新登录',
      'failed to fetch': '无法连接后端服务，请确认后端已启动',
      'networkerror when attempting to fetch resource.': '网络请求失败，请确认后端服务已启动'
    }
    if (exactMap[lower]) {
      return exactMap[lower]
    }
    if (lower.includes('unexpected end of json input') || lower.includes('json.parse')) {
      return '服务器返回内容格式不正确'
    }
    if (lower.includes('ecconnrefused') || lower.includes('connection refused')) {
      return '无法连接后端服务，请确认后端已启动'
    }
    if (lower.includes('load failed')) {
      return '网络请求失败，请检查服务地址或网络连接'
    }
    return raw
  }
  if (status) {
    const statusMap: Record<number, string> = {
      400: '请求参数不正确',
      401: '登录状态已失效，请重新登录',
      403: '没有权限访问该资源',
      404: '请求的资源不存在',
      405: '请求方法不允许',
      500: '服务器内部错误',
      502: '上游服务调用失败',
      503: '服务暂不可用'
    }
    return statusMap[status] || `请求失败，状态码：${status}${statusText ? `，原因：${statusText}` : ''}`
  }
  return '操作失败，请稍后重试'
}
</script>

<style scoped>
:global(html),
:global(body),
:global(#app) {
  width: 100%;
  min-width: 1366px;
  min-height: 100%;
  margin: 0;
  padding: 0;
  -webkit-text-size-adjust: 100%;
}

:global(body) {
  overflow-x: auto;
  -webkit-font-smoothing: inherit !important;
  color: #333 !important;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', 'Helvetica Neue', sans-serif, 'Apple Color Emoji', 'Segoe UI Emoji', 'Segoe UI Symbol' !important;
  font-size: 14px !important;
  line-height: 1.5;
  background: radial-gradient(100% 157.26% at 0 0, rgba(217, 242, 255, .3) 0, rgba(242, 240, 252, .3) 27.87%, rgba(191, 216, 255, .3) 100%);
}

:global(*) {
  box-sizing: border-box;
}

.oauth-callback-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 32px;
  background: radial-gradient(100% 157.26% at 0 0, rgba(217, 242, 255, .32) 0, rgba(242, 240, 252, .32) 27.87%, rgba(191, 216, 255, .32) 100%);
}
.oauth-callback-card {
  width: min(100%, 460px);
  padding: 40px 36px;
  border: 1px solid #e8eef6;
  border-radius: 18px;
  background: rgba(255, 255, 255, .96);
  box-shadow: 0 18px 48px rgba(44, 101, 165, .14);
  text-align: center;
}
.oauth-callback-icon {
  width: 72px;
  height: 72px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  margin-bottom: 20px;
  border-radius: 999px;
  font-size: 34px;
}
.oauth-callback-icon.is-loading {
  color: #2563eb;
  background: rgba(37, 99, 235, .1);
}
.oauth-callback-icon.is-success {
  color: #16a34a;
  background: rgba(22, 163, 74, .1);
}
.oauth-callback-icon.is-error {
  color: #dc2626;
  background: rgba(220, 38, 38, .1);
}
.oauth-callback-icon .is-loading {
  animation: oauth-callback-rotate 1s linear infinite;
}
.oauth-callback-card h1 {
  margin: 0 0 12px;
  color: #172033;
  font-size: 28px;
  font-weight: 800;
}
.oauth-callback-card p {
  margin: 0;
  color: #526174;
  font-size: 15px;
  line-height: 1.7;
}
.oauth-callback-card small {
  display: block;
  margin-top: 16px;
  color: #8a94a6;
  font-size: 13px;
}
@keyframes oauth-callback-rotate {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}
.login-page {
  position: relative;
  min-height: 100vh;
  overflow: hidden;
  font-family: Inter, system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;
  color: #1f2937;
  background:
    linear-gradient(90deg, rgba(235, 248, 255, .86) 0%, rgba(221, 242, 255, .72) 46%, rgba(116, 198, 255, .26) 100%),
    url('/login-bg.jpg') center / cover no-repeat;
}
.login-page::before {
  content: '';
  position: absolute;
  inset: 0;
  background: rgba(255, 255, 255, .08);
  pointer-events: none;
}
.login-page::after {
  content: '';
  position: absolute;
  inset: auto 0 0;
  height: 34%;
  background: linear-gradient(180deg, transparent 0%, rgba(231, 244, 255, .28) 100%);
  pointer-events: none;
}
.login-header {
  position: relative;
  z-index: 2;
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 42px 0 0 54px;
  font-size: 34px;
  font-weight: 800;
  color: #334155;
}
.header-logo {
  width: 56px;
  height: 56px;
  object-fit: contain;
}
.login-shell {
  position: relative;
  z-index: 2;
  min-height: calc(100vh - 96px);
  display: grid;
  grid-template-columns: 624px 400px;
  justify-content: center;
  align-items: center;
  gap: 78px;
  padding: 0 32px 72px;
}
.login-info h1 {
  margin: 0;
  font-size: 44px;
  line-height: 1;
  color: #172033;
  font-weight: 900;
  letter-spacing: -1px;
}
.login-info h1 span {
  color: #3478f6;
}
.login-info-subtitle {
  margin: 10px 0 28px;
  font-size: 13px;
  color: #526174;
}
.feature-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 17px;
}
.feature-card {
  min-height: 130px;
  padding: 22px 22px 19px;
  border-radius: 10px;
  background: rgba(255, 255, 255, .78);
  box-shadow: 0 14px 36px rgba(44, 101, 165, .12);
  backdrop-filter: blur(10px);
}
.feature-icon {
  width: 44px;
  height: 44px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #3478f6;
  font-size: 38px;
  margin-bottom: 6px;
}
.feature-card h3 {
  margin: 0 0 10px;
  color: #1e293b;
  font-size: 20px;
  font-weight: 800;
}
.feature-card p {
  margin: 0;
  color: #64748b;
  font-size: 13px;
  line-height: 1.6;
}
.login-card {
  width: 400px;
  min-height: 452px;
  padding: 46px 42px 48px;
  border-radius: 8px;
  background: rgba(255, 255, 255, .92);
  box-shadow: 0 18px 48px rgba(44, 101, 165, .18);
  color: #172033;
  backdrop-filter: blur(14px);
}
.login-card h2 {
  margin: 0 0 24px;
}
.login-card-title {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
}
.login-card-title-line {
  color: #172033;
  font-size: 27px;
  line-height: 1.28;
  font-weight: 900;
}
.login-card-title-line.is-subtitle {
  font-size: 27px;
}
.login-form :deep(.el-form-item) {
  margin-bottom: 16px;
}
.captcha-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 120px;
  gap: 10px;
  width: 100%;
}
.captcha-image-button {
  width: 120px;
  height: 42px;
  padding: 0;
  border: 0;
  border-radius: 6px;
  background: transparent;
  cursor: pointer;
}
.captcha-image {
  width: 120px;
  height: 42px;
  display: block;
  border-radius: 6px;
}
.login-options {
  display: flex;
  align-items: center;
  justify-content: flex-start;
  margin: -6px 0 8px;
  color: #526174;
  font-size: 13px;
}
.login-form :deep(.el-input__wrapper) {
  min-height: 42px;
  border-radius: 6px;
  box-shadow: 0 0 0 1px #dbe4ef inset;
}
.login-form :deep(.el-input__inner) {
  font-size: 13px;
}
.login-button {
  width: 100%;
  height: 42px;
  border-radius: 4px;
  font-size: 14px;
  font-weight: 700;
  background: #3478f6;
  border-color: #3478f6;
}
.login-button :deep(.el-icon) {
  margin-right: 4px;
}
.login-footer {
  position: absolute;
  z-index: 2;
  left: 0;
  right: 0;
  bottom: 26px;
  text-align: center;
  color: rgba(71, 85, 105, .62);
  font-size: 11px;
}
.admin-layout {
  min-height: 100vh;
  min-width: 1366px;
  display: flex;
  background: radial-gradient(100% 157.26% at 0 0, rgba(217, 242, 255, .3) 0, rgba(242, 240, 252, .3) 27.87%, rgba(191, 216, 255, .3) 100%);
  color: #333 !important;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', 'Helvetica Neue', sans-serif, 'Apple Color Emoji', 'Segoe UI Emoji', 'Segoe UI Symbol' !important;
  font-size: 14px !important;
  line-height: 1.5;
}
.admin-sidebar-shell {
  position: fixed;
  top: 80px;
  left: 0;
  z-index: 100;
  width: 240px;
  height: calc(100vh - 96px);
  padding-left: 16px;
}
.admin-sidebar {
  width: 100%;
  height: 100%;
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 16px 20px;
  overflow-x: hidden;
  overflow-y: auto;
  color: #565960;
  font-family: PingFang SC, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', 'Noto Sans CJK SC', 'Microsoft YaHei', '微软雅黑', sans-serif;
  font-size: 14px;
  font-variant: tabular-nums;
  line-height: 1.5715;
  font-feature-settings: 'tnum';
  user-select: none;
  background: linear-gradient(0deg, #fff, #fff), #fff;
  backdrop-filter: blur(15px);
  border: 0;
  border-radius: 8px;
  box-shadow: none;
}
.sidebar-brand span {
  display: block;
  margin-top: 4px;
  color: #8b9bb3;
  font-size: 11px;
}
.sidebar-menu {
  position: relative;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 18px 0 0;
  margin: 0;
  border: 0;
}
.sidebar-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.sidebar-group-title {
  padding: 0 14px;
  color: #8b9bb3;
  font-size: 12px;
  font-weight: 700;
}
.sidebar-menu-item {
  position: relative;
  height: 42px;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 0 14px;
  border: 0;
  border-radius: 10px;
  background: transparent;
  color: #2f3a4d;
  font-size: 14px;
  font-weight: 500;
  text-align: left;
  cursor: pointer;
  transition: color .18s ease, background-color .18s ease;
}
.sidebar-menu-item:hover {
  color: #2563eb;
  background: rgba(37, 99, 235, .06);
}
.sidebar-menu-item.active {
  color: #2563eb;
  background: transparent;
  font-weight: 600;
  box-shadow: none;
}
.sidebar-menu-item.active::before {
  display: none;
}
.sidebar-menu-item .el-icon {
  font-size: 16px;
  color: inherit;
}
.sidebar-platform-status {
  margin-top: 8px;
  padding: 0 14px;
  color: #94a3b8;
  font-size: 12px;
  line-height: 1.5;
  cursor: default;
}
.sidebar-platform-status-label {
  display: inline-block;
  margin-right: 6px;
}
.sidebar-platform-status strong {
  color: #1f2937;
  font-size: 12px;
  font-weight: 700;
}
.sidebar-platform-tooltip {
  min-width: 180px;
}
.sidebar-platform-tooltip-title {
  margin-bottom: 8px;
  color: rgba(255, 255, 255, .72);
  font-size: 12px;
}
.sidebar-platform-tooltip-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  font-size: 12px;
}
.sidebar-platform-tooltip-item + .sidebar-platform-tooltip-item {
  margin-top: 6px;
}
.sidebar-platform-tooltip-item strong {
  font-weight: 700;
}
.sidebar-platform-tooltip-item .is-connected {
  color: #67c23a;
}
.sidebar-platform-tooltip-item .is-disconnected {
  color: #f56c6c;
}
.admin-main {
  width: 100%;
  min-width: 0;
  margin-left: 256px;
  padding: 0 16px 16px 0;
}
.admin-content-panel {
  min-height: calc(100vh - 96px);
  display: flex;
  flex-direction: column;
  background: #fff;
  border: 0;
  border-radius: 8px;
  box-sizing: border-box;
  padding: 24px;
  margin-top: 80px;
}
.deepseek-tester-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}
.admin-topbar {
  min-height: 64px;
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  z-index: 900;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  background-color: rgba(0, 0, 0, 0);
  transition: background-color .3s linear;
  box-sizing: border-box;
}
.admin-topbar-inner {
  width: 100%;
  min-height: 64px;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 18px;
  padding: 0 16px 0 256px;
  color: #565960;
  font-family: PingFang SC, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', 'Noto Sans CJK SC', 'Microsoft YaHei', '微软雅黑', sans-serif;
  font-size: 14px;
  font-variant: tabular-nums;
  line-height: 1.5715;
  font-feature-settings: 'tnum', 'tnum';
  background: rgba(255, 255, 255, .78);
  backdrop-filter: blur(14px);
  border-bottom: 1px solid rgba(226, 232, 240, .9);
  box-sizing: border-box;
}
.topbar-actions {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-shrink: 0;
}
.topbar-search {
  width: 300px;
  height: 36px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 12px;
  border: 1px solid #d8e0eb;
  border-radius: 10px;
  background: rgba(255, 255, 255, .95);
  color: #94a3b8;
}
.topbar-search input {
  width: 100%;
  border: 0;
  outline: none;
  background: transparent;
  color: #334155;
  font-size: 13px;
}
.topbar-user {
  box-sizing: border-box;
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  margin: 0;
  margin-right: -8px;
  padding: 6px 10px 6px 12px;
  border: 0;
  border-radius: 999px;
  background: transparent;
  color: #565960;
  cursor: pointer;
  font-family: PingFang SC, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', 'Noto Sans CJK SC', 'Microsoft YaHei', '微软雅黑', sans-serif;
  font-size: 14px;
  font-variant: tabular-nums;
  line-height: 1.5715;
  font-feature-settings: 'tnum', 'tnum';
  -webkit-tap-highlight-color: rgba(0, 0, 0, 0);
  transition: background-color .18s ease;
}
.topbar-user:hover {
  background: #eef2fd;
}
.topbar-user-avatar {
  width: 32px;
  height: 32px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  border-radius: 50%;
  background: #fff;
  color: #4e5969;
  box-shadow: 0 2px 6px rgba(15, 23, 42, .08);
}
.topbar-user-avatar.is-popover {
  width: 36px;
  height: 36px;
}
.topbar-user-meta {
  min-width: 0;
  text-align: left;
}
.topbar-user-meta strong {
  display: block;
  max-width: 132px;
  overflow: hidden;
  color: #1f2937;
  font-size: 13px;
  line-height: 1.2;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.topbar-user-meta span {
  display: block;
  max-width: 132px;
  margin-top: 2px;
  overflow: hidden;
  color: #86909c;
  font-size: 12px;
  line-height: 1.2;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.topbar-user-arrow {
  flex-shrink: 0;
  color: #86909c;
  font-size: 12px;
}
.status-pill {
  border: 0;
}
.topbar-user-popover-card {
  margin: -12px;
  background: #fff;
}
.topbar-user-popover-label {
  padding: 16px 16px 10px;
  color: #86909c;
  font-size: 12px;
}
.topbar-user-popover-main {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 0 16px 16px;
}
.topbar-user-popover-meta {
  min-width: 0;
}
.topbar-user-popover-meta strong {
  display: block;
  color: #1f2937;
  font-size: 14px;
  font-weight: 500;
  line-height: 1.3;
}
.topbar-user-popover-meta span {
  display: block;
  margin-top: 4px;
  color: #86909c;
  font-size: 12px;
  line-height: 1.2;
}
.topbar-user-popover-logout {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 14px 16px;
  border: 0;
  border-top: 1px solid #edf2f7;
  background: #fff;
  color: #1f2937;
  font-size: 14px;
  text-align: left;
  cursor: pointer;
}
.topbar-user-popover-logout:hover {
  background: #f8fafc;
}
.content-shell {
  flex: 1 1;
  padding: 0;
}
.hero {
  margin-bottom: 18px;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}
.dashboard-hero {
  padding: 0 0 8px;
  border: 0;
  border-radius: 0;
  background: transparent;
  color: #1f2937;
  box-shadow: none;
}
.hero-kicker {
  display: inline-block;
  margin-bottom: 10px;
  color: #2563eb;
  font-size: 12px;
  font-weight: 700;
}
.hero h1 {
  margin: 0 0 8px;
  font-size: 30px;
  font-weight: 900;
}
.hero p {
  margin: 0;
  color: #64748b;
}
.logout-button {
  flex: none;
}
.card {
  margin-bottom: 18px;
  border: 1px solid #edf2f7;
  border-radius: 12px;
  background: #fff;
  box-shadow: none;
}
.card :deep(.el-card__header) {
  color: #172033;
  font-weight: 900;
  border-bottom-color: #edf2f7;
}
.result {
  color: #409eff;
}
.oauth-tip {
  margin-bottom: 16px;
}
.help-text {
  margin: 6px 0 0;
  color: #909399;
  font-size: 13px;
}
.oauth-form {
  max-width: 900px;
}
.management-form {
  margin-bottom: 18px;
}
.permission-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.permission-tag {
  margin: 0;
}
.authorize-box {
  margin-top: 18px;
}
.table {
  width: 100%;
  margin-top: 12px;
}
.error-text {
  color: #f56c6c;
}
.actions {
  margin-top: 10px;
  display: flex;
  gap: 8px;
}
.card-header-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.header-actions {
  display: flex;
  gap: 8px;
}
.log-summary {
  margin-bottom: 12px;
}
.report-sync-log-box {
  border: 1px solid #e8eef6;
  border-radius: 12px;
  padding: 16px;
  background: #fbfdff;
}
.report-sync-log-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
}
.report-sync-log-header h3 {
  margin: 0 0 6px;
  color: #172033;
  font-size: 16px;
}
.report-sync-log-header p {
  margin: 0;
  color: #64748b;
  font-size: 12px;
}
.report-sync-log-list {
  max-height: 420px;
  overflow: auto;
  border-radius: 8px;
  background: #0f172a;
  padding: 10px;
}
.report-sync-log-empty {
  padding: 18px;
  color: #94a3b8;
  text-align: center;
}
.report-sync-log-item {
  padding: 10px 12px;
  border-left: 3px solid #60a5fa;
  border-radius: 6px;
  background: rgba(255, 255, 255, .06);
  color: #e5e7eb;
}
.report-sync-log-item + .report-sync-log-item {
  margin-top: 8px;
}
.report-sync-log-item.is-error {
  border-left-color: #f87171;
}
.report-sync-log-item.is-warn,
.report-sync-log-item.is-warning {
  border-left-color: #fbbf24;
}
.report-sync-log-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 13px;
}
.report-sync-log-time {
  color: #93c5fd;
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 12px;
}
.report-sync-log-line strong {
  color: #fff;
}
.report-sync-log-fields {
  max-height: 180px;
  margin: 8px 0 0;
  padding: 8px;
  overflow: auto;
  border-radius: 6px;
  background: rgba(15, 23, 42, .85);
  color: #cbd5e1;
  font-size: 12px;
}
.dashboard-stats-row,
.dashboard-grid-row {
  margin-bottom: 16px;
}
.dashboard-stat-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  height: 100%;
  min-height: 128px;
  padding: 20px;
  border: 1px solid #e8eef6;
  border-radius: 14px;
  background: linear-gradient(180deg, #ffffff 0%, #f8fbff 100%);
  box-shadow: 0 10px 30px rgba(15, 23, 42, .05);
}
.dashboard-stat-card strong {
  color: #172033;
  font-size: 30px;
  line-height: 1.1;
  font-weight: 800;
}
.dashboard-stat-card small {
  color: #64748b;
  font-size: 12px;
}
.dashboard-stat-card.is-success {
  background: linear-gradient(180deg, #f0fdf4 0%, #ffffff 100%);
}
.dashboard-stat-card.is-warning {
  background: linear-gradient(180deg, #fff7ed 0%, #ffffff 100%);
}
.dashboard-stat-card.is-accent {
  background: linear-gradient(180deg, #eff6ff 0%, #ffffff 100%);
}
.dashboard-stat-label {
  color: #526174;
  font-size: 13px;
  font-weight: 600;
}
.dashboard-panel {
  height: 100%;
  padding: 20px;
  border: 1px solid #edf2f7;
  border-radius: 14px;
  background: #fff;
}
.dashboard-panel-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}
.dashboard-panel-header h3 {
  margin: 0;
  color: #172033;
  font-size: 16px;
  font-weight: 800;
}
.dashboard-panel-header span {
  color: #8a94a6;
  font-size: 12px;
  text-align: right;
}
.dashboard-ranking-list,
.dashboard-health-list,
.dashboard-plat-list,
.dashboard-note-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.dashboard-ranking-item,
.dashboard-health-item,
.dashboard-plat-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 14px 16px;
  border-radius: 12px;
  background: #f8fbff;
}
.dashboard-ranking-main,
.dashboard-health-item > div,
.dashboard-plat-item > div {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.dashboard-ranking-main strong,
.dashboard-health-item strong,
.dashboard-plat-item strong {
  color: #172033;
}
.dashboard-ranking-main span,
.dashboard-health-item p,
.dashboard-plat-item p,
.dashboard-note-list p {
  margin: 0;
  color: #64748b;
  font-size: 13px;
}
.dashboard-ip-ranking {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 8px;
}
.ip-rank-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-radius: 8px;
  background: #f8fbff;
}
.ip-rank-index {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border-radius: 50%;
  background: #e2e8f0;
  color: #475569;
  font-size: 12px;
  font-weight: 600;
  flex-shrink: 0;
}
.ip-rank-index.ip-rank-top3 {
  background: #3b82f6;
  color: #fff;
}
.ip-rank-addr {
  min-width: 110px;
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 13px;
  color: #1e293b;
}
.ip-rank-count {
  font-size: 12px;
  color: #64748b;
  white-space: nowrap;
}
.platform-switch-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  margin-bottom: 16px;
}
.platform-switch-label {
  color: #526174;
  font-size: 13px;
  font-weight: 700;
}
.compact-form :deep(.el-form-item) {
  margin-bottom: 14px;
}
.authorize-panel {
  min-height: 100%;
}
.json {
  min-height: 120px;
  padding: 12px;
  overflow: auto;
  border-radius: 6px;
  background: #f5f7fa;
}
@media (max-width: 900px) {
  .login-shell {
    grid-template-columns: 1fr;
    gap: 28px;
    justify-items: center;
    align-items: start;
    padding-top: 24px;
  }
  .login-info {
    max-width: 520px;
  }
  .feature-grid {
    grid-template-columns: 1fr;
  }
  .login-card {
    width: min(100%, 400px);
  }
  .admin-sidebar-shell {
    position: static;
    width: 100%;
    height: auto;
    padding-left: 0;
  }
  .admin-sidebar {
    width: 100%;
    height: auto;
    min-height: auto;
    padding: 16px;
    border-radius: 0;
  }
  .sidebar-menu {
    gap: 14px;
  }
  .topbar-search {
    width: 100%;
  }
  .admin-layout {
    display: block;
  }
  .admin-main {
    margin-left: 0;
    padding: 0 20px 20px;
  }
  .admin-content-panel {
    min-height: auto;
    margin-top: 76px;
    padding: 20px;
  }
  .admin-topbar {
    min-width: 0;
    left: 0;
    right: 0;
  }
  .admin-topbar-inner {
    width: 100%;
    min-height: 56px;
    align-items: flex-start;
    flex-direction: column;
    justify-content: center;
    padding: 12px 16px;
  }
  .topbar-actions {
    width: 100%;
    flex-wrap: wrap;
  }
  .content-shell {
    padding: 20px 0 0;
  }
  .hero {
    flex-direction: column;
  }
}
</style>
