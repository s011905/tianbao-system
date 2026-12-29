<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import {
  Files,
  LogOut,
  Table2,
  Users,
  SlidersHorizontal,
  Settings2,
  ArrowRight,
  ShieldCheck,
  LockKeyhole,
  UserRound,
} from 'lucide-vue-next'
import { api, task, roles, busy, error, success, token, remember, type Session } from './api'
import Reports from './Reports.vue'
import Design from './Design.vue'
import Accounts from './Accounts.vue'
import Settings from './Settings.vue'
const account = ref(''),
  password = ref(''),
  session = ref<Session>(),
  view = ref('reports')
const designer = ref<InstanceType<typeof Design>>()
const tabs = computed(() =>
  [
    {
      key: 'reports',
      label: session.value?.user.role === 'reporter' ? '我的填报' : '填报总表',
      icon: Table2,
      show: true,
    },
    {
      key: 'design',
      label: '表单设计',
      icon: SlidersHorizontal,
      show: session.value?.user.role === 'admin',
    },
    { key: 'users', label: '账号管理', icon: Users, show: session.value?.user.role === 'admin' },
    {
      key: 'settings',
      label: '管理设置',
      icon: Settings2,
      show: session.value?.user.role !== 'reporter',
    },
  ].filter((t) => t.show),
)
async function refresh() {
  session.value = await api('session')
}
function dismiss() {
  error.value = ''
  success.value = ''
}
function login() {
  task(async () => {
    const result = await api('login', { username: account.value, password: password.value })
    password.value = ''
    remember(result.token)
    await refresh()
  })
}
function change(key: string) {
  if (busy.value || view.value === key) return
  if (designer.value?.dirty && !confirm('离开将丢失未发布的修改，确认离开？')) return
  error.value = ''
  view.value = key
}
function logout() {
  task(async () => {
    try {
      await api('logout', {})
    } finally {
      remember('')
    }
  })
}
watch(token, (t) => {
  if (!t) {
    session.value = undefined
    view.value = 'reports'
    account.value = ''
    password.value = ''
  }
})
onMounted(() => {
  if (token.value) task(refresh)
})
</script>
<template>
  <div
    class="toast"
    v-if="error || success"
    :class="{ bad: error }"
    role="alert"
    @click="dismiss"
  >
    {{ error || success }} <span>×</span>
  </div>
  <main v-if="!session" class="login">
    <section class="cover">
      <div class="brand">
        <i><Files /></i>
      </div>
      <div class="covertext">
        <p class="eyebrow">工程项目管理</p>
        <h1>招投标信息填报</h1>
        <p>记录项目进展，集中管理填报数据与附件。</p>
      </div>
      <svg viewBox="0 0 740 390" class="bridge" fill="none" aria-hidden="true">
        <defs>
          <linearGradient id="span" x2="0" y2="1">
            <stop stop-color="#a9e6d9" />
            <stop offset="1" stop-color="#a9e6d9" stop-opacity=".1" />
          </linearGradient>
        </defs>
        <circle cx="508" cy="112" r="78" fill="#e5c69a" opacity=".9" />
        <path d="M0 250L90 216L157 227L293 170L449 231L610 165L740 205V390H0Z" fill="#295964" />
        <path d="M0 266L78 240L128 260L270 214L419 276L554 231L676 245L740 220V390H0Z" fill="#367476" />
        <g stroke="url(#span)" stroke-width="2">
          <path
            v-for="i in 12"
            :key="i"
            :d="
              'M368 ' +
              (20 + i * 7) +
              'L' +
              (368 - i * 29) +
              ' ' +
              (235 + i * 4) +
              'M378 ' +
              (20 + i * 7) +
              'L' +
              (378 + i * 29) +
              ' ' +
              (235 - i * 4)
            "
          />
        </g>
        <path d="M365 15H380L391 328H373L371 129L358 328H340Z" fill="#aecfc5" />
        <path d="M0 279L740 181V195L0 300Z" fill="#e8ede3" />
        <path d="M0 300L740 195M95 289L95 355M619 213L619 314" stroke="#8cb5af" stroke-width="9" />
        <path
          v-for="i in 14"
          :key="i"
          :d="'M0 ' + (302 + i * 7) + 'q120 -9 260 0t480 0'"
          stroke="#b3dfd7"
          opacity=".35"
        />
      </svg>
    </section>
    <form class="signin" @submit.prevent="login">
      <div class="brand mobile">
        <i><Files /></i>
      </div>
      <h2>登录系统</h2>
      <p>请使用管理员分配的账号登录</p>
      <label
        >账号
        <div class="withicon">
          <UserRound /><input
            v-model.trim="account"
            autocomplete="username"
            required
            placeholder="请输入账号"
          /></div
      ></label>
      <label
        >密码
        <div class="withicon">
          <LockKeyhole /><input
            type="password"
            v-model="password"
            autocomplete="current-password"
            required
            placeholder="请输入密码"
          /></div
      ></label>
      <button class="primary" :disabled="busy">{{ busy ? '正在验证…' : '登录' }}<ArrowRight /></button>
      <small><ShieldCheck />填报人仅可查看本人的记录及附件</small>
    </form>
  </main>
  <template v-else>
    <header class="top">
      <div class="wrap">
        <div class="brand">
          <i><Files /></i>保密数据填报
        </div>
        <nav>
          <button
            v-for="tab in tabs"
            :key="tab.key"
            :class="{ active: view === tab.key }"
            @click="change(tab.key)"
          >
            <component :is="tab.icon" />{{ tab.label }}
          </button>
        </nav>
        <div class="person">
          <span>{{ session.user.nickname }}</span
          ><small>{{ roles[session.user.role] }}</small
          ><button class="icon" aria-label="退出" title="退出" @click="logout"><LogOut /></button>
        </div>
      </div>
    </header>
    <main class="wrap content">
      <Reports v-if="view === 'reports'" :session="session" />
      <Design ref="designer" v-else-if="view === 'design'" :session="session" @updated="refresh" />
      <Accounts v-else-if="view === 'users'" />
      <Settings v-else :session="session" @updated="refresh" />
    </main>
  </template>
</template>

