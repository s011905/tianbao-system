<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { ArrowUp, ArrowDown, Plus, Trash2, Check } from 'lucide-vue-next'
import { api, task, busy, types, message, copy, type Field, type Session } from './api'
const props = defineProps<{ session: Session }>(),
  emit = defineEmits(['updated'])
const fields = ref(copy(props.session.fields)),
  version = ref(props.session.version)
const visible = computed(() => fields.value.filter((f) => !f.deleted))
const original = ref(JSON.stringify(fields.value))
const dirty = computed(() => original.value !== JSON.stringify(fields.value))
function warn(e: BeforeUnloadEvent) {
  if (dirty.value) {
    e.preventDefault()
    e.returnValue = ''
  }
}
onMounted(() => {
  window.addEventListener('beforeunload', warn)
  task(reload)
})
onBeforeUnmount(() => window.removeEventListener('beforeunload', warn))
defineExpose({ dirty })
async function reload() {
  const s: Session = await api('session')
  fields.value = s.fields
  version.value = s.version
  original.value = JSON.stringify(s.fields)
}
function add() {
  fields.value.push({ key: '', label: '新字段' + (fields.value.length + 1), type: 'text' })
}
function move(i: number, step: number) {
  const x = fields.value.indexOf(visible.value[i]),
    y = fields.value.indexOf(visible.value[i + step])
  const target = fields.value[x]
  fields.value[x] = fields.value[y]
  fields.value[y] = target
}
function remove(f: Field) {
  if (!confirm('从新表单删除「' + f.label + '」？发布后不再展示，历史数据仍会保留。')) return
  if (f.key) {
    f.deleted = true
    f.disabled = true
  } else fields.value.splice(fields.value.indexOf(f), 1)
}
function publish() {
  if (!confirm('确认发布新版本？所有新填报及草稿编辑都将使用新版本。')) return
  task(async () => {
    const cleaned = fields.value.map((f) => ({
      ...f,
      min: f.type === 'number' && typeof f.min === 'number' ? f.min : null,
      max: f.type === 'number' && typeof f.max === 'number' ? f.max : null,
    }))
    await api('publish', { fields: cleaned, version: version.value })
    await reload()
    emit('updated')
    message('表单 v' + version.value + ' 已发布')
  })
}
</script>
<template>
  <div class="heading">
    <div>
      <h1>表单设计</h1>
      <p>
        已发布 v{{ version }} · {{ visible.length }} 个可见定义 · 累计 {{ fields.length }} / 60
        个字段（含历史）
      </p>
    </div>
    <div class="actions">
      <button @click="add" :disabled="fields.length >= 60 || busy"><Plus />增加字段</button
      ><button class="primary" @click="publish" :disabled="busy || !dirty"><Check />发布新版本</button>
    </div>
  </div>
  <section class="card">
    <p class="note">
      “备注”之后的启用字段在开标日期次日由本人补录；开标结果相关字段由专用补录表单控制。已发布字段的类型固定。需要更换类型时，请先停用或删除原字段，再新增字段。停用会隐藏当前列，重新启用可恢复原值。
    </p>
    <div class="scroll">
      <table class="design">
        <thead>
          <tr>
            <th>顺序</th>
            <th>字段名称</th>
            <th>类型</th>
            <th>必填</th>
            <th>选项 / 数值范围</th>
            <th>停用</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(f, i) in visible" :key="f.key || 'new' + i">
            <td>
              <div class="actions">
                <button class="icon" aria-label="上移" :disabled="!i" @click="move(i, -1)">
                  <ArrowUp /></button
                ><button
                  class="icon"
                  aria-label="下移"
                  :disabled="i === visible.length - 1"
                  @click="move(i, 1)"
                >
                  <ArrowDown />
                </button>
              </div>
            </td>
            <td><input aria-label="字段名称" v-model="f.label" maxlength="50" /></td>
            <td>
              <select aria-label="字段类型" v-model="f.type" :disabled="!!f.key">
                <option v-for="(label, type) in types" :value="type">{{ label }}</option>
              </select>
            </td>
            <td>
              <input
                aria-label="必填"
                type="checkbox"
                v-model="f.required"
                :disabled="f.type === 'serial' || f.disabled"
              />
            </td>
            <td>
              <textarea
                v-if="['select', 'multiSelect'].includes(f.type)"
                placeholder="每行一个选项"
                rows="3"
                :disabled="f.key === 'category'"
                :value="f.options?.join('\n')"
                @input="f.options = ($event.target as HTMLTextAreaElement).value.split('\n')"
              ></textarea>
              <div v-else-if="f.type === 'number'" class="actions">
                <input type="number" v-model.number="f.min" placeholder="最小值" /><input
                  type="number"
                  v-model.number="f.max"
                  placeholder="最大值"
                />
              </div>
              <small v-else>—</small>
            </td>
            <td><input aria-label="停用" type="checkbox" v-model="f.disabled" /></td>
            <td>
              <button class="icon danger" aria-label="删除" @click="remove(f)"><Trash2 /></button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <footer>
      <small>{{ dirty ? '有未发布的修改' : '当前表单已发布' }}</small
      ><button class="link" :disabled="!dirty" @click="task(reload)">撤销全部修改</button>
    </footer>
  </section>
</template>
