<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, task, busy, bj, message, type Session } from './api'
const props = defineProps<{ session: Session }>(),
  emit = defineEmits(['updated'])
const date = ref(bj(props.session.deadline).slice(0, 16).replace(' ', 'T')),
  logs = ref<any[]>([]),
  files = ref<any[]>()
const actions: Record<string, string> = {
  login: '登录',
  logout: '退出',
  user: '账号变更',
  users: '账号列表',
  save: '保存',
  submit: '提交',
  return: '退回',
  delete: '删除',
  export: '导出',
  publish: '发布表单',
  deadline: '修改截止时间',
  upload: '上传',
  file: '下载',
  cleanup: '清理附件',
  orphans: '未引用附件',
}
async function load() {
  logs.value = await api('audit')
}
function save() {
  task(async () => {
    await api('deadline', { deadline: date.value ? date.value + ':00+08:00' : '' })
    emit('updated')
    message('截止时间已保存')
    await load()
  })
}
function remove(id: number) {
  if (confirm('确认永久清理此未引用附件？'))
    task(async () => {
      await api('cleanup', { id })
      files.value = await api('orphans')
      await load()
    })
}
onMounted(() => task(load))
</script>
<template>
  <div class="heading">
    <div>
      <h1>管理设置</h1>
      <p>所有时间均为北京时间</p>
    </div>
  </div>
  <section class="card section">
    <h2>统一截止时间</h2>
    <p>留空表示不限制。截止后填报人无法新增、修改、提交或删除。</p>
    <form class="actions" @submit.prevent="save">
      <input aria-label="统一截止时间" type="datetime-local" v-model="date" /><button
        class="primary"
        :disabled="busy"
      >
        保存截止时间</button
      ><button type="button" @click="date = ''">清空</button>
    </form>
  </section>
  <section v-if="session.user.role === 'admin'" class="card section">
    <h2>附件清理</h2>
    <p>
      删除记录或替换附件不会自动删除文件。可检查上传超过 24 小时且未被任何记录引用的文件，每次最多列出
      100 个。
    </p>
    <button
      @click="
        task(async () => {
          files = await api('orphans')
        })
      "
    >
      检查未引用附件
    </button>
    <p v-if="files && !files.length">暂无可清理附件</p>
    <div class="actions" v-for="f in files" :key="f.id">
      {{ f.name }} · {{ Math.ceil(f.size / 1024) }} KB · {{ bj(f.time)
      }}<button class="danger link" @click="remove(f.id)">永久清理</button>
    </div>
  </section>
  <section class="card">
    <div class="filters">
      <h2>最近审计记录</h2>
      <small>最近 200 条</small><button @click="task(load)">刷新</button>
    </div>
    <div class="scroll">
      <table>
        <thead>
          <tr>
            <th>操作时间</th>
            <th>账号</th>
            <th>动作</th>
            <th>目标编号 / 导出条数</th>
            <th>结果</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="a in logs">
            <td>{{ bj(a.time) }}</td>
            <td>{{ a.user }}</td>
            <td>{{ actions[a.action] || a.action }}</td>
            <td>{{ a.target || '—' }}</td>
            <td>{{ a.result === 200 ? '成功' : '失败 ' + a.result }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
