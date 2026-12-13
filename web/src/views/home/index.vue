<script setup>
import {computed, onMounted, onBeforeUnmount, ref} from "vue";
import {useRouter} from "vue-router";
import {useThemeVars} from "naive-ui";
import {appStore} from "../../store/app.js";
import {localStore} from "../../store/local.js";
import PublicHeader from "../../components/PublicHeader.vue";
import HomeIcon from "../../components/HomeIcon.vue";

const router = useRouter()
const themeVars = useThemeVars()
const logged = computed(() => !!localStore().auth.token)
const registerOpen = computed(() => appStore().siteConfig.register === '1')

const entries = computed(() => {
  const list = [
    {title: '登录', desc: '已有账号？进入控制台管理隧道', icon: 'login', action: () => router.push({name: 'Login'})},
  ]
  if (registerOpen.value) {
    list.push({title: '注册', desc: '免费创建账号，几分钟开始穿透', icon: 'user-plus', action: () => router.push({name: 'Login', query: {tab: 'register'}})})
  }
  list.push(
      {title: '帮助文档', desc: '快速上手、功能说明与常见问题', icon: 'book', href: '/docs/'},
      {title: '客户端下载', desc: 'Windows 图形版 / 命令行版、Linux', icon: 'download', action: () => router.push({name: 'Download'})},
  )
  return list
})

const highlights = ['开源自主可控', '多节点统一管理', '套餐计费灵活', '兼容 frpc 官方客户端']

// 能力数据带（真实能力，非虚构运营数字）
const trustStats = [
  {value: '5 种', label: '隧道类型', icon: 'layers'},
  {value: '多节点', label: '统一管理', icon: 'server'},
  {value: '实时', label: '配置生效', icon: 'activity'},
  {value: '0 锁定', label: '兼容官方 frpc', icon: 'check'},
]

// Hero 控制台预览（示意）
const mockTunnels = [
  {type: 'TCP', color: '#3b82f6', name: '远程桌面', addr: 'node-01 · 10003', traffic: '1.2 MB/s', spark: '0,26 15,22 30,24 45,14 60,18 75,9 90,13 105,5 120,10'},
  {type: 'HTTP', color: '#10b981', name: '内网建站', addr: 'app.demo.com', traffic: '860 KB/s', spark: '0,20 15,24 30,16 45,20 60,10 75,15 90,7 105,12 120,6'},
  {type: 'SOCKS5', color: '#a855f7', name: '代理出口', addr: 'node-02 · 1080', traffic: '320 KB/s', spark: '0,24 15,18 30,22 45,16 60,20 75,12 90,17 105,10 120,14'},
]

const useCases = [
  {title: '远程办公', desc: '远程桌面、SSH 连回家里或公司的电脑，随时随地办公。', icon: 'monitor'},
  {title: '建站发布', desc: '用自定义域名把内网 Web 服务发布到公网，无需公网 IP。', icon: 'globe'},
  {title: 'NAS / 私有云', desc: '外网访问家里的 NAS、相册与下载器，数据仍留在自己手中。', icon: 'hard-drive'},
  {title: '联机 / 调试', desc: 'P2P 低延迟直连游戏联机，或临时暴露本地服务联调。', icon: 'zap'},
]

const features = [
  {title: '端口转发', desc: '内网 TCP/UDP 端口映射到节点公网端口，远程桌面、SSH 皆可。', icon: 'repeat'},
  {title: '域名解析', desc: '自定义域名发布内网 HTTP/HTTPS 服务，配合网关服务使用。', icon: 'globe'},
  {title: '私有隧道', desc: '不暴露公网端口，凭访问密钥由访客端接入，更私密安全。', icon: 'shield'},
  {title: 'P2P 隧道', desc: '两端尝试打洞直连，失败自动回退中继，延迟更低。', icon: 'link'},
  {title: '代理隧道', desc: '通过节点提供 SOCKS5 代理（支持认证），把节点作为代理出口。', icon: 'shuffle'},
  {title: '一键导出 frpc 配置', desc: '导出 frpc.toml 配合官方客户端使用，无需 gostc 客户端，配置透明无锁定。', icon: 'download', tag: '新能力', highlight: true},
]

const ways = [
  {
    title: 'gostc 客户端托管', icon: 'server', badge: '省心',
    desc: '下载客户端运行，网页配置自动下发；在线状态、流量统计、运行日志一目了然，适合希望省心托管的用户。',
    points: ['配置实时下发，改完即生效', '在线状态 / 流量 / 日志可视', '故障自动重连与告警'],
  },
  {
    title: 'frpc 官方客户端', icon: 'terminal', badge: '自主',
    desc: '一键导出 frpc.toml，用 frp 官方客户端自行管理进程；配置透明、自主可控，适合熟悉 FRP 的高级用户。',
    points: ['标准 frpc.toml，复制 / 下载即用', '不依赖 gostc 客户端，无锁定', '兼容 frpc 0.72+ 官方版本'],
    cmd: 'frpc -c frpc-remote-desktop.toml',
  },
]

// 运营者视角：计费模型（真实机制，不虚构价格）
const pricing = [
  {title: '积分按量', icon: 'credit-card', desc: '充值积分，按隧道消费扣费，用多少付多少，灵活可控。', points: ['注册即送体验积分', '按隧道套餐计费', '账单流水透明可查']},
  {title: '节点套餐', icon: 'package', desc: '各节点提供速率 / 并发 / 连接 / 流量套餐，按需选择，明码标价。', points: ['多档位速率与并发', '日 / 月 / 年计费周期', '节点功能自由开关']},
  {title: '流量包', icon: 'refresh-ccw', desc: '可叠加流量包，循环计费周期自动重置用量，长期使用更省。', points: ['流量包叠加生效', '周期自动重置', '用量实时统计']},
]

const faqs = [
  {q: '需要公网 IP 吗？', a: '不需要。在内网机器运行 gostc 客户端或官方 frpc，通过平台节点中转，即可把内网服务发布到公网。'},
  {q: '免费吗？怎么计费？', a: '注册免费。创建隧道按所选节点套餐消耗积分，可充值积分或购买流量包，按需付费，账单透明可查。'},
  {q: '安全吗？', a: '支持私有隧道（不暴露公网端口、凭密钥接入）、TLS 加密、IP 白名单与隧道内容审查；数据经你自己的节点中转，自主可控。'},
  {q: '必须用 gostc 客户端吗？', a: '不必须。可一键导出 frpc.toml 配合 frp 官方客户端（0.72+）使用，配置透明、无锁定。'},
  {q: '支持哪些系统？', a: '客户端提供 Windows 图形版 / 命令行版与 Linux；官方 frpc 跨平台，导出配置即可在任意支持的系统运行。'},
  {q: '配置修改多久生效？', a: '网页保存后实时下发到在线客户端，立即生效；离线客户端会在上线后自动对账补推。'},
]

// FAQ 两列：奇偶下标分列，各列独立展开互不影响
const faqCols = computed(() => {
  const cols = [[], []]
  faqs.forEach((f, i) => cols[i % 2].push({...f, idx: i}))
  return cols
})

const steps = [
  {title: '注册登录', desc: '免费创建账号，进入控制台'},
  {title: '创建隧道', desc: '选择节点与套餐，配置转发 / 隧道'},
  {title: '运行或导出', desc: '运行 gostc 客户端，或导出 frpc 配置自行运行'},
]

const goPrimary = () => router.push({name: logged.value ? 'Dashboard' : 'Login'})
const goRegister = () => router.push({name: 'Login', query: {tab: 'register'}})
const openEntry = (item) => item.href ? window.open(item.href, '_blank', 'noopener') : item.action()

// 滚动渐显
const homeRef = ref(null)
let io = null
onMounted(() => {
  const root = homeRef.value
  if (!root) return
  const els = Array.from(root.querySelectorAll('.block, .hero-inner, .hero-preview'))
  const reveal = (el) => el.classList.add('in-view')
  if (!('IntersectionObserver' in window)) {
    els.forEach(reveal)
    return
  }
  els.forEach(el => {
    if (el.getBoundingClientRect().top < window.innerHeight * 0.95) reveal(el)
  })
  root.classList.add('reveal-anim')
  io = new IntersectionObserver((entries) => {
    entries.forEach(e => {
      if (e.isIntersecting) {
        reveal(e.target)
        io.unobserve(e.target)
      }
    })
  }, {threshold: 0.08, rootMargin: '0px 0px -5% 0px'})
  els.forEach(el => {
    if (!el.classList.contains('in-view')) io.observe(el)
  })
})
onBeforeUnmount(() => io?.disconnect())
</script>

<template>
  <div class="home" ref="homeRef">
    <PublicHeader/>

    <!-- ================= Hero ================= -->
    <section class="hero">
      <div class="hero-glow"></div>
      <div class="hero-grid"></div>
      <div class="hero-inner">
        <span class="hero-badge"><span class="badge-dot"></span>开源 · 基于 FRP · Apache-2.0</span>
        <h1 class="hero-title">{{ appStore().siteConfig.title }}</h1>
        <p class="hero-slogan">把内网服务，安全地发布到公网</p>
        <p class="hero-desc">多用户、多节点的内网穿透管理平台。网页配置实时生效，可用 gostc 客户端托管，也能一键导出配置配合 frpc 官方客户端使用。</p>
        <div class="hero-actions">
          <n-button type="primary" size="large" class="cta" @click="goPrimary">{{ logged ? '进入控制台' : '立即使用' }}<HomeIcon name="arrow-right" :size="16"/></n-button>
          <n-button v-if="registerOpen && !logged" size="large" class="ghost" @click="goRegister">免费注册</n-button>
          <n-button size="large" quaternary @click="router.push({name: 'Download'})">客户端下载</n-button>
        </div>
        <div class="hero-highlights">
          <span class="chip" v-for="h in highlights" :key="h"><HomeIcon name="check" :size="14"/>{{ h }}</span>
        </div>
      </div>

      <!-- 控制台产品预览 -->
      <div class="hero-preview">
        <div class="console">
          <div class="console-bar">
            <span class="dot r"></span><span class="dot y"></span><span class="dot g"></span>
            <span class="console-url"><HomeIcon name="lock" :size="12"/>console.gostc · 控制台</span>
          </div>
          <div class="console-body">
            <aside class="console-side">
              <div class="side-logo"></div>
              <div class="side-item active"></div>
              <div class="side-item"></div>
              <div class="side-item"></div>
              <div class="side-item"></div>
              <div class="side-item short"></div>
            </aside>
            <div class="console-main">
              <div class="console-head">
                <span class="console-title">我的隧道</span>
                <span class="console-new">+ 新建隧道</span>
              </div>
              <div class="tunnel-grid">
                <div class="tunnel-card" v-for="t in mockTunnels" :key="t.name">
                  <div class="tc-top">
                    <span class="tc-tag" :style="{color: t.color, background: t.color + '1f'}">{{ t.type }}</span>
                    <span class="tc-online"><i></i>在线</span>
                  </div>
                  <div class="tc-name">{{ t.name }}</div>
                  <svg class="tc-spark" viewBox="0 0 120 32" preserveAspectRatio="none">
                    <polyline :points="t.spark" fill="none" :stroke="t.color" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>
                  </svg>
                  <div class="tc-foot"><span>{{ t.addr }}</span><span class="tc-traffic">{{ t.traffic }}</span></div>
                </div>
              </div>
            </div>
          </div>
        </div>
        <!-- 悬浮导出代码卡 -->
        <div class="code-card">
          <div class="code-head"><span class="code-file"><HomeIcon name="terminal" :size="13"/>frpc.toml</span><span class="code-badge">一键导出</span></div>
          <pre class="code-body"><code><span class="c-key">serverAddr</span> = <span class="c-str">"10.0.0.4"</span>
<span class="c-key">serverPort</span> = <span class="c-num">7000</span>
<span class="c-sec">[auth]</span>
<span class="c-key">token</span> = <span class="c-str">"••••••••"</span>
<span class="c-sec">[[proxies]]</span>
<span class="c-key">name</span> = <span class="c-str">"远程桌面_tcp"</span>
<span class="c-key">type</span> = <span class="c-str">"tcp"</span>
<span class="c-key">remotePort</span> = <span class="c-num">10003</span></code></pre>
        </div>
      </div>
    </section>

    <!-- ================= 能力数据带 ================= -->
    <section class="block trust-block">
      <div class="trust-band">
        <div class="trust-item" v-for="s in trustStats" :key="s.label">
          <div class="trust-icon"><HomeIcon :name="s.icon" :size="20"/></div>
          <div class="trust-value">{{ s.value }}</div>
          <div class="trust-label">{{ s.label }}</div>
        </div>
      </div>
    </section>

    <!-- ================= 快捷入口 ================= -->
    <section class="block">
      <n-grid cols="1 s:2 m:4" responsive="screen" :x-gap="12" :y-gap="12">
        <n-gi v-for="item in entries" :key="item.title">
          <n-card class="entry-card" size="small" @click="openEntry(item)">
            <div class="entry-icon"><HomeIcon :name="item.icon" :size="22"/></div>
            <div class="entry-body">
              <div class="entry-title">{{ item.title }}</div>
              <div class="entry-desc">{{ item.desc }}</div>
            </div>
            <span class="entry-arrow"><HomeIcon name="arrow-right" :size="16"/></span>
          </n-card>
        </n-gi>
      </n-grid>
    </section>

    <!-- ================= 应用场景 ================= -->
    <section class="block">
      <div class="block-head">
        <span class="block-eyebrow">应用场景</span>
        <h2 class="block-title">这些场景，都能搞定</h2>
        <p class="block-sub">无需公网 IP，几分钟把内网服务带到你身边</p>
      </div>
      <n-grid cols="1 s:2 m:4" responsive="screen" :x-gap="14" :y-gap="14">
        <n-gi v-for="item in useCases" :key="item.title">
          <n-card class="feature-card" size="small">
            <div class="feature-icon"><HomeIcon :name="item.icon" :size="22"/></div>
            <div class="feature-title">{{ item.title }}</div>
            <div class="feature-desc">{{ item.desc }}</div>
          </n-card>
        </n-gi>
      </n-grid>
    </section>

    <!-- ================= 核心功能 ================= -->
    <section class="block">
      <div class="block-head">
        <span class="block-eyebrow">核心功能</span>
        <h2 class="block-title">五种隧道，按需选用</h2>
        <p class="block-sub">覆盖常见内网穿透场景，还能一键导出官方 frpc 配置</p>
      </div>
      <n-grid cols="1 s:2 m:3" responsive="screen" :x-gap="14" :y-gap="14">
        <n-gi v-for="item in features" :key="item.title">
          <n-card class="feature-card" :class="{'feature-card--highlight': item.highlight}" size="small">
            <span v-if="item.tag" class="feature-tag">{{ item.tag }}</span>
            <div class="feature-icon"><HomeIcon :name="item.icon" :size="22"/></div>
            <div class="feature-title">{{ item.title }}</div>
            <div class="feature-desc">{{ item.desc }}</div>
          </n-card>
        </n-gi>
      </n-grid>
    </section>

    <!-- ================= 两种使用方式 ================= -->
    <section class="block">
      <div class="block-head">
        <span class="block-eyebrow">灵活接入</span>
        <h2 class="block-title">怎么用，你说了算</h2>
        <p class="block-sub">托管省心，或导出配置自主运行，两种方式任选</p>
      </div>
      <n-grid cols="1 m:2" responsive="screen" :x-gap="14" :y-gap="14">
        <n-gi v-for="item in ways" :key="item.title">
          <n-card class="way-card" size="small">
            <div class="way-head">
              <div class="way-icon"><HomeIcon :name="item.icon" :size="24"/></div>
              <div class="way-title">{{ item.title }}<span class="way-badge">{{ item.badge }}</span></div>
            </div>
            <p class="way-desc">{{ item.desc }}</p>
            <ul class="way-points">
              <li v-for="p in item.points" :key="p"><HomeIcon name="check" :size="15"/>{{ p }}</li>
            </ul>
            <div v-if="item.cmd" class="way-cmd"><span class="cmd-prompt">$</span>{{ item.cmd }}</div>
          </n-card>
        </n-gi>
      </n-grid>
    </section>

    <!-- ================= 套餐计费 ================= -->
    <section class="block">
      <div class="block-head">
        <span class="block-eyebrow">套餐计费</span>
        <h2 class="block-title">按需付费，透明可控</h2>
        <p class="block-sub">积分按量 · 节点套餐 · 流量包，灵活组合</p>
      </div>
      <n-grid cols="1 m:3" responsive="screen" :x-gap="14" :y-gap="14">
        <n-gi v-for="item in pricing" :key="item.title">
          <n-card class="price-card" size="small">
            <div class="price-icon"><HomeIcon :name="item.icon" :size="22"/></div>
            <div class="price-title">{{ item.title }}</div>
            <p class="price-desc">{{ item.desc }}</p>
            <ul class="price-points">
              <li v-for="p in item.points" :key="p"><HomeIcon name="check" :size="15"/>{{ p }}</li>
            </ul>
          </n-card>
        </n-gi>
      </n-grid>
      <div class="price-cta">
        <n-button type="primary" class="cta" @click="router.push({name: 'NormalGostNode'})">查看节点套餐<HomeIcon name="arrow-right" :size="16"/></n-button>
        <n-button quaternary tag="a" href="/docs/" target="_blank">了解计费规则</n-button>
      </div>
    </section>

    <!-- ================= 三步开始 ================= -->
    <section class="block">
      <div class="block-head">
        <span class="block-eyebrow">快速上手</span>
        <h2 class="block-title">三步开始</h2>
        <p class="block-sub">几分钟完成一次内网穿透</p>
      </div>
      <div class="steps">
        <div class="step" v-for="(item, index) in steps" :key="item.title">
          <div class="step-num">{{ index + 1 }}</div>
          <div class="step-title">{{ item.title }}</div>
          <div class="step-desc">{{ item.desc }}</div>
        </div>
      </div>
    </section>

    <!-- ================= FAQ ================= -->
    <section class="block">
      <div class="block-head">
        <span class="block-eyebrow">常见问题</span>
        <h2 class="block-title">你可能想了解</h2>
      </div>
      <div class="faq">
        <div class="faq-col" v-for="(col, ci) in faqCols" :key="ci">
          <details class="faq-item" v-for="f in col" :key="f.q" :open="f.idx === 0">
            <summary><span>{{ f.q }}</span><HomeIcon name="arrow-right" :size="16" class="faq-arrow"/></summary>
            <div class="faq-a">{{ f.a }}</div>
          </details>
        </div>
      </div>
    </section>

    <!-- ================= CTA ================= -->
    <section class="block">
      <div class="cta-band">
        <div class="cta-glow"></div>
        <div class="cta-text">准备好把内网服务发布到公网了吗？</div>
        <div class="cta-sub">注册免费，几分钟即可建立第一条隧道</div>
        <div class="cta-actions">
          <n-button type="primary" size="large" class="cta" @click="goPrimary">{{ logged ? '进入控制台' : '立即使用' }}<HomeIcon name="arrow-right" :size="16"/></n-button>
          <n-button v-if="registerOpen && !logged" size="large" class="ghost" @click="goRegister">免费注册</n-button>
          <n-button size="large" quaternary tag="a" href="/docs/" target="_blank">查看文档</n-button>
        </div>
      </div>
    </section>

    <!-- ================= 富页脚 ================= -->
    <footer class="footer">
      <div class="footer-cols">
        <div class="footer-brand">
          <div class="footer-logo">{{ appStore().siteConfig.title }}</div>
          <p class="footer-tag">把内网服务，安全地发布到公网。开源、多节点、无锁定的内网穿透管理平台。</p>
          <a class="footer-github" href="https://github.com/PonChunhui/gostc-open" target="_blank" rel="noopener"><HomeIcon name="github" :size="16"/>GitHub · Apache-2.0</a>
        </div>
        <div class="footer-col">
          <div class="footer-col-title">产品</div>
          <a href="/docs/" target="_blank" rel="noopener">端口转发</a>
          <a href="/docs/" target="_blank" rel="noopener">域名解析</a>
          <a href="/docs/" target="_blank" rel="noopener">私有隧道 / P2P</a>
          <a href="/docs/" target="_blank" rel="noopener">导出 frpc 配置</a>
        </div>
        <div class="footer-col">
          <div class="footer-col-title">资源</div>
          <a href="/docs/" target="_blank" rel="noopener">帮助文档</a>
          <router-link :to="{name: 'Download'}">客户端下载</router-link>
          <router-link :to="{name: 'NormalGostNode'}">节点套餐</router-link>
          <a href="https://github.com/PonChunhui/gostc-open" target="_blank" rel="noopener">开源仓库</a>
        </div>
        <div class="footer-col">
          <div class="footer-col-title">开始</div>
          <router-link :to="{name: 'Login'}">登录</router-link>
          <router-link v-if="registerOpen" :to="{name: 'Login', query: {tab: 'register'}}">免费注册</router-link>
          <router-link :to="{name: 'NormalBill'}">账单流水</router-link>
          <a href="/docs/" target="_blank" rel="noopener">计费说明</a>
        </div>
      </div>
      <div class="footer-bottom">
        <span>{{ appStore().siteConfig.title }}<span v-if="appStore().siteConfig.system?.version"> · {{ appStore().siteConfig.system.version }}</span> · Apache-2.0</span>
        <a href="https://beian.miit.gov.cn" target="_blank" rel="noopener">蜀ICP备2022011421号-1</a>
      </div>
    </footer>
  </div>
</template>

<style lang="scss" scoped>
.home {
  --primary: v-bind('themeVars.primaryColor');
  --primary-hover: v-bind('themeVars.primaryColorHover');
  --border: v-bind('themeVars.borderColor');
  --card: v-bind('themeVars.cardColor');
  --body: v-bind('themeVars.bodyColor');
  --text-1: v-bind('themeVars.textColor1');
  --text-2: v-bind('themeVars.textColor2');
  --text-3: v-bind('themeVars.textColor3');

  min-height: 100vh;
  color: var(--text-2);
}

/* ================= Hero ================= */
.hero {
  position: relative;
  overflow: hidden;
  padding: 104px 20px 40px;
  text-align: center;

  .hero-glow {
    position: absolute;
    inset: -20%;
    pointer-events: none;
    background:
        radial-gradient(640px 340px at 50% -60px, color-mix(in srgb, var(--primary) 18%, transparent), transparent 70%),
        radial-gradient(440px 260px at 84% 6%, color-mix(in srgb, var(--primary-hover) 12%, transparent), transparent 70%),
        radial-gradient(400px 240px at 10% 20%, color-mix(in srgb, var(--primary) 9%, transparent), transparent 70%);
    animation: aurora 22s ease-in-out infinite alternate;
  }

  .hero-grid {
    position: absolute;
    inset: 0;
    pointer-events: none;
    background-image:
        linear-gradient(color-mix(in srgb, var(--text-3) 9%, transparent) 1px, transparent 1px),
        linear-gradient(90deg, color-mix(in srgb, var(--text-3) 9%, transparent) 1px, transparent 1px);
    background-size: 46px 46px;
    -webkit-mask-image: radial-gradient(680px 380px at 50% 0, #000 0%, transparent 75%);
    mask-image: radial-gradient(680px 380px at 50% 0, #000 0%, transparent 75%);
    opacity: .5;
  }

  .hero-inner {
    position: relative;
    max-width: 820px;
    margin: 0 auto;
  }

  .hero-badge {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 5px 15px;
    border-radius: 999px;
    font-size: .82em;
    letter-spacing: .5px;
    color: var(--primary);
    background: color-mix(in srgb, var(--primary) 12%, transparent);
    border: 1px solid color-mix(in srgb, var(--primary) 28%, transparent);
    margin-bottom: 22px;
    backdrop-filter: blur(4px);

    .badge-dot {
      width: 7px;
      height: 7px;
      border-radius: 50%;
      background: var(--primary);
      box-shadow: 0 0 0 0 color-mix(in srgb, var(--primary) 50%, transparent);
      animation: ping 2.4s ease-out infinite;
    }
  }

  .hero-title {
    font-size: clamp(2.1rem, 4.4vw, 3.2rem);
    line-height: 1.08;
    letter-spacing: 1px;
    margin: 0;
    font-weight: 800;
    color: var(--text-1);
  }

  .hero-slogan {
    font-size: 1.35em;
    font-weight: 700;
    margin: 18px 0 12px;
    background: linear-gradient(90deg, var(--primary), var(--primary-hover), var(--primary));
    background-size: 220% auto;
    -webkit-background-clip: text;
    background-clip: text;
    color: transparent;
    animation: shimmer 7s linear infinite;
  }

  .hero-desc {
    margin: 0 auto 34px;
    max-width: 640px;
    line-height: 1.8;
    color: var(--text-3);
  }

  .hero-actions {
    display: flex;
    gap: 12px;
    justify-content: center;
    flex-wrap: wrap;
  }

  .hero-highlights {
    display: flex;
    gap: 10px;
    justify-content: center;
    flex-wrap: wrap;
    margin-top: 30px;

    .chip {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      padding: 6px 13px;
      border-radius: 999px;
      font-size: .82em;
      color: var(--text-2);
      border: 1px solid var(--border);
      background: color-mix(in srgb, var(--card) 70%, transparent);
      backdrop-filter: blur(6px);
      transition: transform .2s ease, border-color .2s ease, box-shadow .2s ease;

      svg { color: var(--primary); }

      &:hover {
        transform: translateY(-2px);
        border-color: color-mix(in srgb, var(--primary) 55%, transparent);
        box-shadow: 0 4px 14px color-mix(in srgb, var(--primary) 16%, transparent);
      }
    }
  }
}

/* ---- 控制台产品预览 ---- */
.hero-preview {
  position: relative;
  max-width: 920px;
  margin: 52px auto 0;
  padding: 0 8px;

  .console {
    position: relative;
    border-radius: 14px;
    overflow: hidden;
    border: 1px solid var(--border);
    background: var(--card);
    box-shadow: 0 30px 70px -20px color-mix(in srgb, var(--primary) 28%, transparent), 0 12px 30px rgba(0, 0, 0, .12);
    text-align: left;
  }

  .console-bar {
    display: flex;
    align-items: center;
    gap: 7px;
    padding: 11px 14px;
    border-bottom: 1px solid var(--border);
    background: color-mix(in srgb, var(--text-3) 6%, var(--card));

    .dot { width: 11px; height: 11px; border-radius: 50%; }
    .dot.r { background: #ff5f57; }
    .dot.y { background: #febc2e; }
    .dot.g { background: #28c840; }

    .console-url {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      margin-left: 12px;
      padding: 3px 12px;
      border-radius: 7px;
      font-size: .74em;
      color: var(--text-3);
      background: color-mix(in srgb, var(--text-3) 8%, transparent);
    }
  }

  .console-body { display: flex; min-height: 280px; }

  .console-side {
    flex: none;
    width: 132px;
    padding: 16px 12px;
    border-right: 1px solid var(--border);
    background: color-mix(in srgb, var(--text-3) 4%, var(--card));
    display: flex;
    flex-direction: column;
    gap: 11px;

    .side-logo { width: 60%; height: 16px; border-radius: 5px; background: linear-gradient(90deg, var(--primary), var(--primary-hover)); margin-bottom: 8px; }
    .side-item { height: 11px; border-radius: 5px; background: color-mix(in srgb, var(--text-3) 18%, transparent); }
    .side-item.active { background: color-mix(in srgb, var(--primary) 45%, transparent); }
    .side-item.short { width: 65%; }
  }

  .console-main { flex: 1; padding: 18px; min-width: 0; }

  .console-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 16px;

    .console-title { font-weight: 700; color: var(--text-1); font-size: .98em; }
    .console-new {
      font-size: .76em;
      padding: 4px 12px;
      border-radius: 7px;
      color: #fff;
      background: linear-gradient(90deg, var(--primary), var(--primary-hover));
    }
  }

  .tunnel-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; }

  .tunnel-card {
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 12px;
    background: color-mix(in srgb, var(--text-3) 3%, var(--card));

    .tc-top { display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px; }
    .tc-tag { font-size: .66em; font-weight: 700; padding: 2px 7px; border-radius: 5px; letter-spacing: .3px; }
    .tc-online { display: inline-flex; align-items: center; gap: 5px; font-size: .68em; color: #10b981;
      i { width: 6px; height: 6px; border-radius: 50%; background: #10b981; box-shadow: 0 0 0 3px rgba(16, 185, 129, .18); }
    }
    .tc-name { font-size: .82em; font-weight: 600; color: var(--text-1); margin-bottom: 8px; }
    .tc-spark { width: 100%; height: 30px; display: block; opacity: .9; }
    .tc-foot { display: flex; justify-content: space-between; font-size: .66em; color: var(--text-3); margin-top: 6px;
      .tc-traffic { color: var(--text-2); font-weight: 600; }
    }
  }

  /* 悬浮代码卡 */
  .code-card {
    position: absolute;
    right: -6px;
    bottom: -34px;
    width: 268px;
    border-radius: 12px;
    overflow: hidden;
    border: 1px solid color-mix(in srgb, var(--primary) 30%, var(--border));
    background: #1e1e2e;
    box-shadow: 0 24px 50px -12px rgba(0, 0, 0, .45);
    animation: float 6s ease-in-out infinite;
    text-align: left;

    .code-head {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 9px 12px;
      background: rgba(255, 255, 255, .05);
      border-bottom: 1px solid rgba(255, 255, 255, .08);

      .code-file { display: inline-flex; align-items: center; gap: 6px; font-size: .74em; color: #cdd6f4; }
      .code-badge { font-size: .64em; font-weight: 700; color: #fff; padding: 2px 8px; border-radius: 999px; background: linear-gradient(90deg, var(--primary), var(--primary-hover)); }
    }

    .code-body {
      margin: 0;
      padding: 12px 14px;
      font-size: .72em;
      line-height: 1.7;
      font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
      color: #cdd6f4;
      overflow-x: auto;

      .c-key { color: #89b4fa; }
      .c-str { color: #a6e3a1; }
      .c-num { color: #fab387; }
      .c-sec { color: #f38ba8; }
    }
  }
}

/* 主 CTA */
.cta {
  position: relative;
  overflow: hidden;
  box-shadow: 0 6px 18px color-mix(in srgb, var(--primary) 35%, transparent);

  :deep(.n-button__content) { display: inline-flex; align-items: center; gap: 6px; }

  &::after {
    content: '';
    position: absolute;
    top: 0;
    left: -130%;
    width: 55%;
    height: 100%;
    background: linear-gradient(120deg, transparent, rgba(255, 255, 255, .4), transparent);
    transform: skewX(-20deg);
    transition: left .65s ease;
    pointer-events: none;
  }

  &:hover::after { left: 140%; }
}

/* ================= 区块 ================= */
.block {
  max-width: 1100px;
  margin: 0 auto;
  padding: 34px 20px;

  .block-head { text-align: center; margin-bottom: 28px; }

  .block-eyebrow {
    display: inline-block;
    font-size: .76em;
    font-weight: 700;
    letter-spacing: 1.5px;
    text-transform: uppercase;
    color: var(--primary);
    padding: 3px 12px;
    border-radius: 999px;
    background: color-mix(in srgb, var(--primary) 10%, transparent);
    margin-bottom: 14px;
  }

  .block-title {
    font-size: 1.6em;
    font-weight: 800;
    margin: 0;
    color: var(--text-1);
    position: relative;
    display: inline-block;
    padding-bottom: 12px;

    &::after {
      content: '';
      position: absolute;
      left: 50%;
      bottom: 0;
      transform: translateX(-50%);
      width: 42px;
      height: 3px;
      border-radius: 2px;
      background: linear-gradient(90deg, var(--primary), var(--primary-hover));
    }
  }

  .block-sub { margin: 12px 0 0; font-size: .94em; color: var(--text-3); }
}

/* 能力数据带 */
.trust-block { padding-top: 56px; }
.trust-band {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 12px;
  padding: 22px;
  border-radius: 16px;
  border: 1px solid var(--border);
  background:
      radial-gradient(500px 160px at 50% 0, color-mix(in srgb, var(--primary) 8%, transparent), transparent 70%),
      color-mix(in srgb, var(--card) 75%, transparent);
  backdrop-filter: blur(8px);

  .trust-item { text-align: center; padding: 8px; }
  .trust-icon {
    width: 40px; height: 40px; margin: 0 auto 10px;
    border-radius: 10px; display: flex; align-items: center; justify-content: center;
    color: var(--primary);
    background: color-mix(in srgb, var(--primary) 12%, transparent);
  }
  .trust-value { font-size: 1.35em; font-weight: 800; color: var(--text-1); }
  .trust-label { font-size: .82em; color: var(--text-3); margin-top: 2px; }
}

/* 滚动渐显 */
.home.reveal-anim {
  .block, .hero-inner, .hero-preview {
    opacity: 0;
    transform: translateY(30px);
    transition: opacity .7s ease, transform .7s ease;
  }
  .block.in-view, .hero-inner.in-view, .hero-preview.in-view { opacity: 1; transform: none; }
  .block.in-view :deep(.n-gi) { animation: rise .55s ease both; }
  .block.in-view :deep(.n-gi:nth-child(2)) { animation-delay: .07s; }
  .block.in-view :deep(.n-gi:nth-child(3)) { animation-delay: .14s; }
  .block.in-view :deep(.n-gi:nth-child(4)) { animation-delay: .21s; }
  .block.in-view :deep(.n-gi:nth-child(5)) { animation-delay: .28s; }
  .block.in-view :deep(.n-gi:nth-child(6)) { animation-delay: .35s; }
}

/* ================= 高级卡片系统（共享基底） ================= */
.entry-card,
.feature-card,
.way-card,
.price-card {
  position: relative;
  overflow: hidden;
  height: 100%;
  border-radius: 16px;
  border: 1px solid var(--border);
  background: linear-gradient(180deg, var(--card) 0%, color-mix(in srgb, var(--primary) 3.5%, var(--card)) 100%);
  box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 16px 32px -22px color-mix(in srgb, var(--primary) 38%, transparent);
  transition: transform .28s cubic-bezier(.2, .7, .3, 1), box-shadow .28s ease, border-color .28s ease;

  :deep(.n-card__content) { padding: 22px !important; }

  /* 角落装饰辉光 */
  &::before {
    content: '';
    position: absolute;
    top: -46px; right: -46px;
    width: 150px; height: 150px;
    background: radial-gradient(circle, color-mix(in srgb, var(--primary) 18%, transparent), transparent 70%);
    opacity: .45;
    transition: opacity .3s ease;
    pointer-events: none;
  }

  /* 悬浮渐变描边环 */
  &::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
    padding: 1.5px;
    background: linear-gradient(135deg, var(--primary), var(--primary-hover) 45%, color-mix(in srgb, var(--primary) 18%, transparent) 85%);
    -webkit-mask: linear-gradient(#fff 0 0) content-box, linear-gradient(#fff 0 0);
    -webkit-mask-composite: xor;
    mask-composite: exclude;
    opacity: 0;
    transition: opacity .3s ease;
    pointer-events: none;
  }

  &:hover {
    transform: translateY(-6px);
    border-color: color-mix(in srgb, var(--primary) 45%, transparent);
    box-shadow: 0 1px 2px rgba(0, 0, 0, .04), 0 26px 50px -20px color-mix(in srgb, var(--primary) 48%, transparent);
    &::before { opacity: 1; }
    &::after { opacity: 1; }
  }
}

/* 内边距：覆盖全局 .n-card__content { padding:0 !important }，提升优先级确保生效 */
.home .entry-card :deep(.n-card__content),
.home .feature-card :deep(.n-card__content),
.home .way-card :deep(.n-card__content),
.home .price-card :deep(.n-card__content) {
  padding: 22px !important;
}

/* 渐变图标徽标（白色图标 + 辉光） */
.entry-icon,
.feature-icon,
.way-icon,
.price-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  background: linear-gradient(135deg, var(--primary), var(--primary-hover));
  box-shadow: 0 8px 18px -6px color-mix(in srgb, var(--primary) 55%, transparent);
  transition: transform .28s cubic-bezier(.2, .7, .3, 1), box-shadow .28s ease;
}

/* ================= 入口卡片 ================= */
.entry-card {
  cursor: pointer;

  :deep(.n-card__content) { display: flex; align-items: center; gap: 14px; }

  &:hover {
    .entry-icon { transform: scale(1.08); }
    .entry-arrow { transform: translateX(4px); color: var(--primary); }
  }

  .entry-icon { flex: none; width: 42px; height: 42px; border-radius: 11px; }
  .entry-body { flex: 1; min-width: 0; }
  .entry-title { font-size: 1.05em; font-weight: 700; margin-bottom: 4px; color: var(--text-1); }
  .entry-desc { font-size: .85em; color: var(--text-3); }
  .entry-arrow { flex: none; display: inline-flex; color: var(--text-3); transition: transform .22s ease, color .22s ease; }
}

/* ================= 功能 / 场景卡片 ================= */
.feature-card {
  &:hover .feature-icon { transform: scale(1.1) rotate(-4deg); box-shadow: 0 12px 24px -6px color-mix(in srgb, var(--primary) 65%, transparent); }

  .feature-icon { width: 48px; height: 48px; border-radius: 13px; margin-bottom: 16px; }
  .feature-title { font-size: 1.06em; font-weight: 700; margin-bottom: 8px; color: var(--text-1); }
  .feature-desc { font-size: .88em; line-height: 1.7; color: var(--text-3); }
  .feature-tag {
    position: absolute; top: 14px; right: 14px;
    padding: 3px 10px; border-radius: 999px; font-size: .72em; font-weight: 700; color: #fff;
    background: linear-gradient(90deg, var(--primary), var(--primary-hover));
    box-shadow: 0 3px 10px color-mix(in srgb, var(--primary) 45%, transparent);
  }
}

/* 新能力高亮卡：常驻渐变描边 + 呼吸光晕 */
.feature-card--highlight {
  border-color: color-mix(in srgb, var(--primary) 50%, transparent);
  background: linear-gradient(180deg, color-mix(in srgb, var(--primary) 9%, var(--card)), color-mix(in srgb, var(--primary) 4%, var(--card)));
  animation: glowPulse 3.6s ease-in-out infinite;
  &::before { opacity: 1; }
  &::after { opacity: 1; }
}

/* ================= 两种使用方式 ================= */
.way-card {
  &:hover .way-icon { transform: scale(1.08); box-shadow: 0 12px 24px -6px color-mix(in srgb, var(--primary) 65%, transparent); }

  .way-head { display: flex; align-items: center; gap: 14px; margin-bottom: 14px; }
  .way-icon { flex: none; width: 52px; height: 52px; border-radius: 14px; }
  .way-title { font-size: 1.14em; font-weight: 700; color: var(--text-1); display: flex; align-items: center; gap: 8px; }
  .way-badge {
    padding: 2px 9px; border-radius: 999px; font-size: .7em; font-weight: 700; color: var(--primary);
    background: color-mix(in srgb, var(--primary) 12%, transparent);
    border: 1px solid color-mix(in srgb, var(--primary) 28%, transparent);
  }
  .way-desc { margin: 0 0 16px; font-size: .9em; line-height: 1.75; color: var(--text-3); }
  .way-points {
    list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 10px;
    li { display: flex; align-items: center; gap: 9px; font-size: .88em; color: var(--text-2);
      svg { flex: none; color: var(--primary); }
    }
  }
  .way-cmd {
    margin-top: 18px; padding: 11px 14px; border-radius: 10px;
    font-family: 'SFMono-Regular', Consolas, Menlo, monospace; font-size: .8em;
    color: #a6e3a1; background: #1e1e2e;
    box-shadow: inset 0 0 0 1px rgba(255, 255, 255, .06);
    .cmd-prompt { color: #89b4fa; margin-right: 8px; }
  }
}

/* ================= 套餐计费 ================= */
.price-card {
  &:hover .price-icon { transform: scale(1.08); box-shadow: 0 12px 24px -6px color-mix(in srgb, var(--primary) 65%, transparent); }

  .price-icon { width: 48px; height: 48px; border-radius: 13px; margin-bottom: 16px; }
  .price-title { font-size: 1.12em; font-weight: 700; color: var(--text-1); margin-bottom: 8px; }
  .price-desc { margin: 0 0 16px; font-size: .88em; line-height: 1.7; color: var(--text-3); }
  .price-points {
    list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 9px;
    li { display: flex; align-items: center; gap: 9px; font-size: .85em; color: var(--text-2);
      svg { flex: none; color: var(--primary); }
    }
  }
}
.price-cta { display: flex; gap: 12px; justify-content: center; flex-wrap: wrap; margin-top: 28px; }

/* ================= 三步 ================= */
.steps {
  display: flex; gap: 12px; position: relative;

  &::before {
    content: '';
    position: absolute; top: 21px; left: 16.66%; right: 16.66%; height: 2px;
    background: linear-gradient(90deg, color-mix(in srgb, var(--primary) 30%, transparent), color-mix(in srgb, var(--primary-hover) 30%, transparent));
  }

  .step {
    flex: 1; text-align: center; position: relative; padding: 0 8px;
    &:hover .step-num { transform: scale(1.12); box-shadow: 0 0 0 6px color-mix(in srgb, var(--primary) 18%, transparent), 0 6px 18px color-mix(in srgb, var(--primary) 35%, transparent); }
  }
  .step-num {
    width: 42px; height: 42px; margin: 0 auto 14px; border-radius: 50%;
    display: flex; align-items: center; justify-content: center; font-weight: 700; color: #fff;
    background: linear-gradient(135deg, var(--primary), var(--primary-hover));
    box-shadow: 0 0 0 5px color-mix(in srgb, var(--primary) 15%, transparent);
    position: relative; z-index: 1; transition: transform .25s ease, box-shadow .25s ease;
  }
  .step-title { font-weight: 600; margin-bottom: 4px; color: var(--text-1); }
  .step-desc { font-size: .88em; color: var(--text-3); }
}

/* ================= FAQ ================= */
.faq { max-width: 960px; margin: 0 auto; display: grid; grid-template-columns: 1fr 1fr; gap: 12px; align-items: start; }
.faq-col { display: flex; flex-direction: column; gap: 12px; min-width: 0; }
.faq-item {
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--card);
  overflow: hidden;
  transition: border-color .2s ease, box-shadow .2s ease;

  &[open] { border-color: color-mix(in srgb, var(--primary) 45%, transparent); box-shadow: 0 6px 20px color-mix(in srgb, var(--primary) 10%, transparent); }

  summary {
    list-style: none;
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 16px 18px;
    font-weight: 600;
    color: var(--text-1);
    user-select: none;

    &::-webkit-details-marker { display: none; }
    .faq-arrow { flex: none; color: var(--text-3); transition: transform .25s ease; transform: rotate(90deg); }
  }

  &[open] summary .faq-arrow { transform: rotate(-90deg); color: var(--primary); }

  .faq-a { padding: 0 18px 18px; font-size: .9em; line-height: 1.8; color: var(--text-3); }
}

/* ================= CTA ================= */
.cta-band {
  position: relative;
  overflow: hidden;
  padding: 44px 24px;
  text-align: center;
  border-radius: 20px;
  border: 1px solid color-mix(in srgb, var(--primary) 30%, transparent);
  background:
      radial-gradient(460px 200px at 50% 0, color-mix(in srgb, var(--primary) 16%, transparent), transparent 70%),
      color-mix(in srgb, var(--primary) 5%, var(--card));

  .cta-glow {
    position: absolute; inset: 0; pointer-events: none;
    background: radial-gradient(300px 120px at 80% 100%, color-mix(in srgb, var(--primary-hover) 12%, transparent), transparent 70%);
  }
  .cta-text { position: relative; font-size: 1.4em; font-weight: 800; color: var(--text-1); margin-bottom: 10px; }
  .cta-sub { position: relative; font-size: .92em; color: var(--text-3); margin-bottom: 24px; }
  .cta-actions { position: relative; display: flex; gap: 12px; justify-content: center; flex-wrap: wrap; }
}

/* ================= 富页脚 ================= */
.footer {
  max-width: 1100px;
  margin: 30px auto 0;
  padding: 44px 20px 32px;
  border-top: 1px solid var(--border);
  font-size: .9em;
  color: var(--text-3);

  .footer-cols { display: grid; grid-template-columns: 2fr 1fr 1fr 1fr; gap: 28px; }

  .footer-logo { font-size: 1.2em; font-weight: 800; color: var(--text-1); margin-bottom: 12px; }
  .footer-tag { margin: 0 0 16px; line-height: 1.7; max-width: 280px; }
  .footer-github {
    display: inline-flex; align-items: center; gap: 7px;
    padding: 6px 13px; border-radius: 8px; border: 1px solid var(--border);
    color: var(--text-2); text-decoration: none; transition: border-color .2s ease, color .2s ease;
    &:hover { border-color: color-mix(in srgb, var(--primary) 55%, transparent); color: var(--primary); }
  }

  .footer-col { display: flex; flex-direction: column; gap: 11px; }
  .footer-col-title { font-weight: 700; color: var(--text-1); margin-bottom: 3px; }
  .footer-col a { color: var(--text-3); text-decoration: none; transition: color .2s ease; &:hover { color: var(--primary); } }

  .footer-bottom {
    display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 10px;
    margin-top: 36px; padding-top: 22px; border-top: 1px solid var(--border); font-size: .92em;
    a { color: var(--text-3); text-decoration: none; &:hover { color: var(--primary); } }
  }
}

/* ================= 动画 ================= */
@keyframes rise { from { opacity: 0; transform: translateY(16px); } to { opacity: 1; transform: none; } }
@keyframes aurora { from { transform: translate3d(-2%, -1%, 0) scale(1); } to { transform: translate3d(2%, 2%, 0) scale(1.06); } }
@keyframes shimmer { to { background-position: 220% center; } }
@keyframes float { 0%, 100% { transform: translateY(0); } 50% { transform: translateY(-10px); } }
@keyframes ping { 0% { box-shadow: 0 0 0 0 color-mix(in srgb, var(--primary) 45%, transparent); } 70%, 100% { box-shadow: 0 0 0 7px color-mix(in srgb, var(--primary) 0%, transparent); } }
@keyframes glowPulse { 0%, 100% { box-shadow: 0 0 0 0 color-mix(in srgb, var(--primary) 0%, transparent); } 50% { box-shadow: 0 8px 26px 0 color-mix(in srgb, var(--primary) 22%, transparent); } }

@media (prefers-reduced-motion: reduce) {
  .home.reveal-anim .block,
  .home.reveal-anim .hero-inner,
  .home.reveal-anim .hero-preview,
  .home.reveal-anim .block.in-view :deep(.n-gi) { opacity: 1; transform: none; transition: none; animation: none; }
  .hero .hero-glow, .hero .hero-badge .badge-dot, .hero .hero-slogan, .feature-card--highlight, .hero-preview .code-card { animation: none; }
  .entry-card, .feature-card, .way-card, .price-card, .chip, .step-num, .entry-arrow, .entry-icon, .feature-icon, .way-icon, .price-icon, .cta, .cta::after, .faq-item, .faq-arrow { transition: none; }
  .entry-card::before, .entry-card::after, .feature-card::before, .feature-card::after, .way-card::before, .way-card::after, .price-card::before, .price-card::after { transition: none; }
}

@media (max-width: 900px) {
  .hero-preview .code-card { display: none; }
  .hero-preview .tunnel-grid { grid-template-columns: repeat(2, 1fr); }
  .footer .footer-cols { grid-template-columns: 1fr 1fr; }
}

@media (max-width: 600px) {
  .hero { padding: 60px 16px 32px;
    .hero-title { font-size: 2.2em; }
    .hero-slogan { font-size: 1.15em; }
  }
  .hero-preview { margin-top: 36px;
    .console-side { display: none; }
    .tunnel-grid { grid-template-columns: 1fr; }
    .console-body { min-height: auto; }
  }
  .trust-band { grid-template-columns: repeat(2, 1fr); }
  .faq { grid-template-columns: 1fr; }
  .steps { flex-direction: column; gap: 24px; &::before { display: none; } }
  .footer .footer-cols { grid-template-columns: 1fr; gap: 22px; }
}
</style>