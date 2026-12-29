<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { UserPlus, ChevronLeft, ChevronRight } from 'lucide-vue-next'
import { api, task, busy, error, roles, copy, message, type Account } from './api'
import Modal from './Modal.vue'
const users = ref<Account[]>([]),
  count = ref(0),
  page = ref(1)
const draft = ref<Account>(),
  pass = ref(''),
  repeat = ref(''),
  show = ref(false)
async function load(n = 1) {
  const result = await api('users?page=' + n)
  users.value = result.users
  count.value = result.count
  page.value = n
}
onMounted(() => task(() => load()))
function close() {
  draft.value = undefined
  pass.value = ''
  repeat.value = ''
  show.value = false
  error.value = ''
}
function edit(u?: Account) {
  close()
  draft.value = u
    ? copy(u)
    : { id: 0, username: '', nickname: '', role: 'reporter', version: 0, disabled: false }
}
function save() {
  task(async () => {
    if (pass.value !== repeat.value) throw Error('两次密码不一致')
    await api('user', { ...draft.value, password: pass.value })
    close()
    message('账号设置已保存')
    await load(page.value)
  })
}
</script>
<template>
  <div class="heading">
    <div>
      <h1>账号管理</h1>
      <p>共 {{ count }} 个账号 · 停用、角色变更或重置密码会撤销原有会话</p>
    </div>
    <button class="primary" @click="edit()"><UserPlus />开通账号</button>
  </div>
  <section class="card">
    <div class="scroll">
      <table>
        <thead>
          <tr>
            <th>账号</th>
            <th>姓名</th>
            <th>角色</th>
            <th>状态</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="u in users" :key="u.id">
            <td class="strong">{{ u.username }}</td>
            <td>{{ u.nickname }}</td>
            <td>{{ roles[u.role] }}</td>
            <td>
              <span class="badge" :class="u.disabled ? 'returned' : 'submitted'">{{
                u.disabled ? '停用' : '启用'
              }}</span>
            </td>
            <td>
              <small v-if="u.role === 'admin'">系统账号受保护</small
              ><button v-else class="link" @click="edit(u)">编辑</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <footer>
      <small>每页 50 个账号</small>
      <div class="actions">
        <button
          class="icon"
          aria-label="上一页"
          :disabled="page === 1"
          @click="task(() => load(page - 1))"
        >
          <ChevronLeft /></button
        >{{ page }} / {{ Math.ceil(count / 50)
        }}<button
          class="icon"
          aria-label="下一页"
          :disabled="page * 50 >= count"
          @click="task(() => load(page + 1))"
        >
          <ChevronRight />
        </button>
      </div>
    </footer>
  </section>
  <Modal v-if="draft" :title="draft.id ? '编辑账号' : '开通账号'" @close="close">
    <form @submit.prevent="save">
      <div class="body grid">
        <label
          >账号<input
            required
            v-model.trim="draft.username"
            :disabled="!!draft.id"
            maxlength="50"
            placeholder="至少 3 位，以字母开头"
            autocomplete="off"
        /></label>
        <label>姓名<input required maxlength="100" v-model.trim="draft.nickname" /></label>
        <label
          >角色<select v-model="draft.role">
            <option value="reporter">填报人</option>
            <option value="manager">汇总员</option>
          </select></label
        >
        <label class="inline"><input type="checkbox" v-model="draft.disabled" />停用账号</label>
        <label
          >{{ draft.id ? '重置密码' : '初始密码'
          }}<input
            :type="show ? 'text' : 'password'"
            v-model="pass"
            :required="!draft.id"
            autocomplete="new-password"
            minlength="12"
            maxlength="128"
        /></label>
        <label
          >确认密码<input
            :type="show ? 'text' : 'password'"
            v-model="repeat"
            :required="!!pass"
            autocomplete="new-password"
            minlength="12"
            maxlength="128"
        /></label>
        <label class="inline"><input type="checkbox" v-model="show" />显示密码</label>
        <small>12 至 128 位，含字母和数字。{{ draft.id ? '留空则不修改。' : '' }}</small>
      </div>
      <footer>
        <button type="button" :disabled="busy" @click="close">取消</button
        ><button class="primary" :disabled="busy">保存账号设置</button>
      </footer>
    </form></Modal
  >
</template>
