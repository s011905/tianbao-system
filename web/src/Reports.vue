<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, reactive, watch } from 'vue'
import {
  Plus,
  RefreshCw,
  Download,
  Clock3,
  Search,
  ChevronLeft,
  ChevronRight,
  Paperclip,
  Inbox,
  ArrowDownToLine,
} from 'lucide-vue-next'
import {
  api,
  busy,
  task,
  copy,
  download,
  error,
  display,
  statuses,
  bj,
  message,
  type Entry,
  type Session,
} from './api'
import lossReasons from './loss-reasons.json'
import Modal from './Modal.vue'
import LocationPicker from './LocationPicker.vue'
import ExtraFields from './ExtraFields.vue'
const props = defineProps<{ session: Session }>()
const role = props.session.user.role,
  reporter = role === 'reporter'
const form = ref(copy(props.session)),
  active = computed(() => form.value.fields.filter((f) => !f.disabled && !f.deleted))
const list = ref<Entry[]>([]),
  page = ref(1),
  count = ref(0),
  clock = ref(Date.now())
const closed = computed(() => !!form.value.deadline && clock.value >= Date.parse(form.value.deadline))
const query = reactive({ project: '', user: '', status: '' }),
  applied = ref('')
const dialog = ref(''),
  reason = ref(''),
  row = ref<Entry>(),
  data = ref<Record<string, any>>({}),
  files = ref<Record<string, File>>({})
const timer = setInterval(() => (clock.value = Date.now()), 5000)
onUnmounted(() => clearInterval(timer))
const canEdit = (r: Entry) => reporter && !closed.value && r.status !== 'submitted'
const kind=(label:string)=>({'开标结果':'result','中标价':'winning','中标价（万元）':'winning','合同价':'contract','合同价（万元）':'contract','未中标':'loss','未中标原因':'loss','延期开标时间':'postponed','延期开标日期':'postponed','预后/延期开标时间':'postponed'}[label]||'')
const initialFields=computed(()=>{const i=active.value.findIndex(f=>f.key==='x_remark'||f.label==='备注');return active.value.filter((f,n)=>(i<0||n<=i)&&!kind(f.label))})
const extraFields=computed(()=>active.value.filter(f=>!initialFields.value.includes(f)&&!kind(f.label)))
const resultColumns=computed(()=>[{key:'result',label:'开标结果'},{key:'winning',label:'中标价（万元）'},{key:'contract',label:'合同价（万元）'},{key:'loss',label:'未中标原因'},{key:'postponed',label:'延期开标时间'}].filter(x=>!active.value.some(f=>kind(f.label)===x.key)))
const extraData=ref<Record<string,any>>({})
const outcomeData = reactive({result:'',winningPrice:'' as number|string,contractPrice:'' as number|string,lossReason:'',postponedDate:''})
const outcomeCell=(r:Entry,k:string)=>k==='result'?outcomeLabel(r.outcome?.result):k==='winning'?r.outcome?.winningPrice??'—':k==='contract'?r.outcome?.contractPrice??'—':k==='loss'?r.outcome?.lossReason||'—':r.outcome?.postponedDate||'—'
const outcomeLabel=(value:string)=>({qualified:'预审合格',won:'中标',lost:'未中标',postponed:'延期'}[value]||'尚未补录')
const canOutcome=(r:Entry)=>reporter&&r.owner===props.session.user.id&&r.status==='submitted'&&!!r.outcome?.unlocksAt&&clock.value>=Date.parse(r.outcome.unlocksAt)
watch(()=>outcomeData.result,(value)=>{if(value!=='lost')outcomeData.lossReason='';if(value!=='won'){outcomeData.winningPrice='';outcomeData.contractPrice=''};if(value!=='postponed')outcomeData.postponedDate=''}, {flush:'sync'})
const serial = (i: number) => (page.value - 1) * 20 + i + 1
const noProject = computed(() => !active.value.some((f) => f.key === 'x_project'))
async function load(n = page.value) {
  const result = await api('reports?page=' + n + '&' + applied.value)
  list.value = result.records
  count.value = result.count
  page.value = result.page
  form.value.fields = result.fields
  form.value.version = result.version
  form.value.deadline = result.deadline
  clock.value = Date.now()
}
function search(reset = false) {
  if (reset) Object.assign(query, { project: '', user: '', status: '' })
  task(async () => {
    const previous = applied.value
    applied.value = new URLSearchParams(query).toString()
    try {
      await load(1)
    } catch (e) {
      applied.value = previous
      throw e
    }
  })
}
function show(kind: string, r?: Entry) {
  error.value = ''
  row.value = r
  reason.value = ''
  files.value = {}
  data.value = copy(r?.data || {})
  for (const f of active.value) {
    if (f.type === 'multiSelect')
      data.value[f.key] = (data.value[f.key] || []).filter((v: string) => f.options?.includes(v))
    if (['boolean', 'select'].includes(f.type) && data.value[f.key] == null) data.value[f.key] = ''
  }
  if(kind==='outcome'){Object.assign(outcomeData,{result:r?.outcome?.result||'',winningPrice:r?.outcome?.winningPrice??'',contractPrice:r?.outcome?.contractPrice??'',lossReason:r?.outcome?.lossReason||'',postponedDate:r?.outcome?.postponedDate||''});extraData.value=Object.fromEntries(extraFields.value.filter(f=>r?.outcome?.data?.[f.key]!=null).map(f=>[f.key,copy(r!.outcome.data[f.key])]))}
  dialog.value = kind
}
function pick(key: string, e: Event) {
  const f = (e.target as HTMLInputElement).files?.[0]
  if (!f) {
    delete files.value[key]
    return
  }
  if (f.size > 20 * 1024 * 1024 || f.size === 0) {
    ;(e.target as HTMLInputElement).value = ''
    delete files.value[key]
    error.value = '附件须大于 0 且不超过 20 MB'
    return
  }
  files.value[key] = f
}
function closeDialog() {
  dialog.value = ''
  error.value = ''
}
function perform() {
  task(async () => {
    const r = row.value
    const p = { id: r?.id || 0, version: r?.version || 0 }
    const action = dialog.value
    if(action==='outcome'){
      await api('outcome',{id:r!.id,version:r?.outcome?.version||0,result:outcomeData.result,winningPrice:outcomeData.result==='won'&&outcomeData.winningPrice!==''?Number(outcomeData.winningPrice):null,contractPrice:outcomeData.result==='won'&&outcomeData.contractPrice!==''?Number(outcomeData.contractPrice):null,lossReason:outcomeData.result==='lost'?outcomeData.lossReason:'',postponedDate:outcomeData.result==='postponed'?outcomeData.postponedDate:'',data:extraData.value})
    } else if (action === 'save') {
      for (const [k, file] of Object.entries(files.value)) {
        const b = new FormData()
        b.append('file', file)
        data.value[k] = (await api('upload', b)).id
        delete files.value[k]
      }
      await api('save', { ...p, data: Object.fromEntries(initialFields.value.filter(f=>data.value[f.key]!=null).map(f=>[f.key,data.value[f.key]])), formVersion: form.value.version })
      if (!r) {
        applied.value = ''
        Object.assign(query, { project: '', user: '', status: '' })
        page.value = 1
      }
    } else await api(action, { ...p, reason: reason.value })
    dialog.value = ''
    message(
      { outcome:'开标结果已保存', save: '已保存，可继续编辑或提交', submit: '已提交', delete: '记录已删除', return: '已退回' }[
        action
      ] || '操作完成',
    )
    await load()
  })
}
onMounted(() => {
  // The login request may still be finishing when Vue mounts the list.
  if (!busy.value) return void task(() => load())
  const stop = watch(busy, (pending) => {
    if (!pending) {
      stop()
      void task(() => load())
    }
  })
})
</script>
<template>
  <div class="heading">
    <div>
      <h1>{{ reporter ? '我的填报' : '填报总表' }}</h1>
      <p>
        <Clock3 />{{
          form.deadline
            ? (closed ? '已截止 · ' : '截止时间 · ') + bj(form.deadline) + ' 北京时间'
            : '未设置填报截止时间'
        }}
      </p>
    </div>
    <div class="actions">
      <button @click="task(() => load())" :disabled="busy"><RefreshCw />刷新</button>
      <button class="primary" v-if="reporter" :disabled="closed || busy" @click="show('save')">
        <Plus />新增
      </button>
      <button class="primary" v-else :disabled="busy" @click="task(() => download('export?' + applied))">
        <Download />导出总表
      </button>
    </div>
  </div>
  <section class="card">
    <form class="filters" @submit.prevent="search()">
      <div class="withicon" v-if="!noProject">
        <Search /><input placeholder="搜索项目名称" aria-label="项目名称" v-model.trim="query.project" />
      </div>
      <input
        v-if="!reporter"
        v-model.trim="query.user"
        placeholder="填报人姓名或账号"
        aria-label="填报人"
      />
      <select aria-label="状态" v-model="query.status">
        <option value="">全部状态</option>
        <option v-for="(name, key) in statuses" :value="key">{{ name }}</option>
      </select>
      <button :disabled="busy">查询</button
      ><button type="button" class="link" @click="search(true)">重置</button>
      <small>表单 v{{ form.version }} · 共 {{ count }} 条记录</small>
    </form>
    <div class="scroll">
      <table class="records">
        <thead>
          <tr>
            <th v-for="f in active" :key="f.key">{{ f.label }}</th>
            <th v-for="c in resultColumns" :key="c.key">{{c.label}}</th><th>填报人</th>
            <th>最新填报时间</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(r, i) in list" :key="r.id">
            <td v-for="f in active" :key="f.key" :class="{ strong: f.key === 'x_project' }">
              <template v-if="f.type === 'serial'">{{ serial(i) }}</template>
              <button
                v-else-if="f.type === 'attachment' && r.data[f.key]"
                class="link"
                @click="task(() => download('file?id=' + r.data[f.key]))"
              >
                <Paperclip />下载
              </button>
              <template v-else>{{ display(f, r.data[f.key]) }}</template>
            </td>
            <td v-for="c in resultColumns" :key="c.key">{{outcomeCell(r,c.key)}}</td><td>{{ r.name }}</td>
            <td>
              <span class="nowrap">{{ bj(r.updated) }}</span
              ><small>表单 v{{ r.formVersion }}</small
              ><span class="reason" v-if="r.reason">退回原因：{{ r.reason }}</span>
            </td>
            <td>
              <div class="actions">
                <span class="badge" :class="r.status">{{ statuses[r.status] }}</span>
                <button class="link" @click="show('view', r)">查看</button>
                <button v-if="canOutcome(r)" class="link" @click="show('outcome',r)">{{r.outcome?.result?'修改开标结果':'补录开标结果'}}</button>
                <small v-else-if="reporter&&r.status==='submitted'">{{r.outcome?.unlocksAt?bj(r.outcome.unlocksAt)+' 开放补录':r.outcome?.hint}}</small>
                <template v-if="canEdit(r)"
                  ><button class="link" @click="show('save', r)">编辑</button
                  ><button class="link" @click="show('submit', r)">提交</button></template
                >
                <button
                  v-if="canEdit(r) || (role === 'admin' && r.status !== 'submitted')"
                  class="link danger"
                  @click="show('delete', r)"
                >
                  删除
                </button>
                <button
                  v-if="!reporter && r.status === 'submitted'"
                  class="link"
                  @click="show('return', r)"
                >
                  退回
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="!list.length" class="empty">
      <Inbox />
      <h3>暂无填报记录</h3>
      <p>
        {{
          applied
            ? '请调整查询条件'
            : reporter
              ? '点击「新增」开始填写项目信息'
              : '填报人保存后，记录将在这里显示'
        }}
      </p>
    </div>
    <footer>
      <small>每页 20 条 · 默认包含草稿、已提交和已退回</small>
      <div class="actions">
        <button
          class="icon"
          aria-label="上一页"
          :disabled="page <= 1 || busy"
          @click="task(() => load(page - 1))"
        >
          <ChevronLeft /></button
        >{{ page }} / {{ Math.max(1, Math.ceil(count / 20))
        }}<button
          class="icon"
          aria-label="下一页"
          :disabled="page * 20 >= count || busy"
          @click="task(() => load(page + 1))"
        >
          <ChevronRight />
        </button>
      </div>
    </footer>
  </section>
  <Modal
    v-if="dialog"
    @close="dialog = ''"
    :title="
      dialog === 'outcome' ? '补录开标结果' : dialog === 'save'
        ? '填报'
        : dialog === 'view'
          ? '记录详情'
          : dialog === 'return'
            ? '退回修改'
            : dialog === 'delete'
              ? '删除记录'
              : '确认提交'
    "
  >
    <form @submit.prevent="perform">
      <div class="body">
        <p class="reason" v-if="row?.reason">退回原因：{{ row.reason }}</p>
        <template v-if="dialog==='outcome'">
          <h3>{{row?.data.x_project||'所选项目'}}</h3><p class="hint">金额单位：万元。原项目内容保持锁定，合同价可稍后补充。</p>
          <label>开标结果 *<select v-model="outcomeData.result" required><option value="">请选择</option><option value="qualified">预审合格</option><option value="won">中标</option><option value="lost">未中标</option><option value="postponed">延期</option></select></label>
          <template v-if="outcomeData.result==='won'"><label>中标价（万元） *<input type="number" min="0" max="1000000000000" step="any" v-model.number="outcomeData.winningPrice" required></label><label>合同价（万元）<input type="number" min="0" max="1000000000000" step="any" v-model.number="outcomeData.contractPrice"></label></template>
          <label v-else-if="outcomeData.result==='lost'">未中标原因 *<select v-model="outcomeData.lossReason" required><option value="">请选择</option><option v-for="reason in lossReasons" :key="reason">{{reason}}</option></select></label>
          <label v-if="outcomeData.result==='postponed'">延期开标时间 *<input aria-label="延期开标时间" type="date" required v-model="outcomeData.postponedDate"><small>新日期次日北京时间00:00重新开放补录。</small></label>
          <ExtraFields :fields="extraFields" v-model="extraData" />
        </template>
        <template v-else-if="dialog === 'save'"
          ><p class="hint">表单 v{{ form.version }} · 标有 * 的为必填项。备注之后的信息须在项目提交且开标日期次日补录。</p>
          <div class="grid">
            <label
              v-for="f in initialFields"
              :key="f.key"
              :class="{ full: ['textarea', 'attachment', 'multiSelect'].includes(f.type) }"
            >
              <span>{{ f.label }} <b v-if="f.required">*</b></span>
              <input
                v-if="f.type === 'serial'"
                readonly
                :value="row ? serial(list.findIndex((r) => r.id === row?.id)) : '保存后按列表自动编号'"
              />
              <LocationPicker v-else-if="f.type==='location'" v-model="data[f.key]" :required="f.required" />
              <textarea
                v-else-if="f.type === 'textarea'"
                rows="3"
                v-model="data[f.key]"
                :required="f.required"
                maxlength="10000"
              ></textarea>
              <select v-else-if="f.type === 'select'" v-model="data[f.key]" :required="f.required">
                <option value="">请选择</option>
                <option
                  v-for="(o, i) in f.options"
                  :value="f.key === 'category' ? ['a', 'b', 'c'][i] : o"
                >
                  {{ o }}
                </option>
              </select>
              <select v-else-if="f.type === 'boolean'" v-model="data[f.key]" :required="f.required">
                <option value="">请选择</option>
                <option :value="true">是</option>
                <option :value="false">否</option>
              </select>
              <div v-else-if="f.type === 'multiSelect'" class="checks">
                <label v-for="o in f.options"
                  ><input type="checkbox" :value="o" v-model="data[f.key]" />{{ o }}</label
                >
              </div>
              <template v-else-if="f.type === 'attachment'"
                ><input
                  type="file"
                  :required="f.required && !data[f.key]"
                  @change="pick(f.key, $event)"
                /><small>{{
                  data[f.key] ? '已关联附件 #' + data[f.key] + '，重新选择将替换' : '单个附件上限 20 MB'
                }}</small></template
              >
              <input
                v-else-if="f.type === 'number'"
                type="number"
                step="any"
                v-model.number="data[f.key]"
                :min="f.min ?? undefined"
                :max="f.max ?? undefined"
                :required="f.required"
              />
              <input
                v-else
                :type="f.type"
                v-model="data[f.key]"
                :required="f.required"
                maxlength="500"
              />
            </label></div
        ></template>
        <dl v-else-if="dialog === 'view' && row">
          <template v-for="f in active"
            ><dt>{{ f.label }}</dt>
            <dd>
              <button
                type="button"
                class="link"
                v-if="f.type === 'attachment' && row.data[f.key]"
                @click="task(() => download('file?id=' + row?.data[f.key]))"
              >
                <ArrowDownToLine />下载附件
              </button>
              <template v-else>{{
                f.type === 'serial'
                  ? serial(list.findIndex((r) => r.id === row?.id))
                  : display(f, row.data[f.key])
              }}</template>
            </dd></template
          >
          <template v-for="c in resultColumns"><dt>{{c.label}}</dt><dd>{{outcomeCell(row,c.key)}}</dd></template>
          <template v-if="row.outcome?.updated"><dt>结果补录人及时间</dt><dd>{{row.outcome.updatedBy}} · {{bj(row.outcome.updated)}}</dd></template>
          <dt>填报人</dt>
          <dd>{{ row.name }} · {{ statuses[row.status] }} · 表单 v{{ row.formVersion }}</dd>
          <dt>最新填报时间</dt>
          <dd>{{ bj(row.updated) }}</dd>
        </dl>
        <template v-else
          ><h3>{{ row?.data.x_project || '所选记录' }}</h3>
          <label v-if="dialog === 'return'"
            >退回原因<textarea rows="4" required maxlength="1000" v-model.trim="reason"></textarea>
          </label>
          <p v-else>
            {{
              dialog === 'delete'
                ? '删除后无法恢复，关联附件不会立即删除。确认删除该记录？'
                : '提交后记录将锁定，须退回后才能再次修改。'
            }}
          </p></template
        >
      </div>
      <footer>
        <button
          type="button"
          :disabled="busy"
          @click="closeDialog"
        >
          {{ dialog === 'view' ? '关闭' : '取消' }}
        </button>
        <button
          v-if="dialog !== 'view'"
          :disabled="busy"
          :class="dialog === 'delete' ? 'red' : 'primary'"
        >
          {{
            dialog === 'outcome' ? '保存结果' : dialog === 'save'
              ? '保存'
              : dialog === 'delete'
                ? '确认删除'
                : dialog === 'return'
                  ? '确认退回'
                  : '确认提交'
          }}
        </button>
      </footer>
    </form></Modal
  >
</template>

