'use strict';
const fs=require('node:fs/promises'),path=require('node:path'),crypto=require('node:crypto');
const ExcelJS=require(require.resolve('exceljs',{paths:[path.dirname(require.resolve('@nocobase/plugin-action-export'))]}));
module.exports=(plugin,{audit,identity,run,validateFile})=>{
 const db=plugin.app.db, schemaPath=path.join(plugin.dir,'forms.json');let queue=Promise.resolve();
 const base=[{key:'report_title',label:'填报标题',type:'text',required:true},{key:'content',label:'填报内容',type:'textarea'}, {key:'amount',label:'金额（元）',type:'number',required:true},{key:'report_date',label:'填报日期',type:'date'},{key:'category',label:'类别',type:'select',options:['自投','其它1','其它2']},{key:'privateAttachmentId',label:'附件',type:'attachment'}];
 const read=async()=>{try{return JSON.parse(await fs.readFile(schemaPath,'utf8'))}catch(e){if(e.code==='ENOENT')return {current:1,versions:[{version:1,fields:base}]};throw e}};
 const serialize=fn=>{const p=queue.then(fn);queue=p.catch(()=>{});return p};
 const requireAdmin=(ctx,u)=>{if(!u.accountAdmin)ctx.throw(403,'仅系统管理员可执行');};
 const userState=async ctx=>{
  const id=ctx.state.currentUser?.id;if(!id)return;
  const u=await db.getModel('users').findByPk(id);if(!u||u.tbDisabled)ctx.throw(403,'账号已停用，请联系管理员');
  if(u.tbTokensValidAfter){let payload;try{payload=JSON.parse(Buffer.from((ctx.get('authorization')||'').split(' ')[1].split('.')[1],'base64url'))}catch{}if(!payload?.iat||payload.iat<=Number(u.tbTokensValidAfter))ctx.throw(401,'会话已失效，请重新登录');}
 };
 const validate=async(ctx,p,u)=>{
  const book=await read();const version=p.formVersion==null?book.current:Number(p.formVersion);
  const existing=p.id?await db.getModel('monthly_report').findByPk(p.id):null;
  if(existing){if(['draft','returned'].includes(existing.status||'draft')){if(version!==book.current)ctx.throw(409,'退回记录须先按最新表单编辑保存');}else if(version!==Number(existing.formVersion||1))ctx.throw(409,'历史记录须使用原表单版本');}
  else if(version!==book.current)ctx.throw(409,'新记录须使用当前表单版本');
  const form=book.versions.find(x=>x.version===version);if(!form)ctx.throw(409,'表单版本已变化，请刷新');
  const obj=p.extraData||{};if(!obj||Array.isArray(obj)||typeof obj!=='object')ctx.throw(400,'自定义字段格式无效');
  const extra={};const known=new Set(form.fields.filter(f=>f.key.startsWith('x_')).map(f=>f.key));
  for(const key of Object.keys(obj)){if(!known.has(key))ctx.throw(400,'包含未定义字段');}
  for(const f of form.fields){if(f.disabled)continue;if(f.autoNumber){extra[f.key]=existing?String(existing.id):null;continue;}const custom=f.key.startsWith('x_');let v=custom?obj[f.key]:p[f.key];
   const empty=v==null||v===''||(Array.isArray(v)&&v.length===0);
   if(empty){if(f.required)ctx.throw(400,f.label+'为必填项');if(custom)extra[f.key]=null;continue;}
   if(f.type==='number'&&((f.min!=null&&Number(v)<f.min)||(f.max!=null&&Number(v)>f.max)))ctx.throw(400,f.label+'超出范围');
   if(custom){
    if(['text','textarea'].includes(f.type)){if(typeof v!=='string'||v.length>(f.type==='text'?500:10000))ctx.throw(400,f.label+'长度或类型无效');}
    else if(f.type==='number'){if(typeof v==='boolean'||typeof v==='object'||!Number.isFinite(Number(v)))ctx.throw(400,f.label+'必须是数字');v=Number(v);if((f.min!=null&&v<f.min)||(f.max!=null&&v>f.max))ctx.throw(400,f.label+'超出范围');}
    else if(f.type==='date'){if(typeof v!=='string'||!/^\d{4}-\d{2}-\d{2}$/.test(v)||isNaN(Date.parse(v))||new Date(v).toISOString().slice(0,10)!==v)ctx.throw(400,f.label+'日期无效');}
    else if(f.type==='select'){if(!f.options.includes(v))ctx.throw(400,f.label+'选项无效');}
    else if(f.type==='multiSelect'){if(!Array.isArray(v)||v.some(x=>!f.options.includes(x)))ctx.throw(400,f.label+'选项无效');v=[...new Set(v)];}
    else if(f.type==='boolean'){if(typeof v!=='boolean')ctx.throw(400,f.label+'必须为是或否');}
    else if(f.type==='attachment'){v=await validateFile(ctx,v,u);}
    extra[f.key]=v;
   }
  }
  // Disabled values remain in history; an edit cannot erase them silently.
  for(const f of form.fields.filter(f=>f.disabled&&f.key.startsWith('x_'))){if(existing?.extraData&&Object.hasOwn(existing.extraData,f.key))extra[f.key]=existing.extraData[f.key];}
  return {extraData:extra,formVersion:version};
 };
 const safeUser=async m=>{const roles=(await m.getRoles()).map(r=>r.name);return {id:m.id,username:m.username,nickname:m.nickname,roles,disabled:!!m.tbDisabled,protected:roles.some(r=>['root','admin'].includes(r))};};
 const target=async(ctx,u)=>{const id=ctx.action.params.values?.id;if(!/^\d+$/.test(String(id)))ctx.throw(400,'用户编号无效');if(String(id)===u.id)ctx.throw(403,'不可在此修改当前管理员');const m=await db.getModel('users').findByPk(id);if(!m)ctx.throw(404);if((await safeUser(m)).protected)ctx.throw(403,'系统管理员账号受保护');return m};
 const password=ctx=>{const p=ctx.action.params.values?.password;if(typeof p!=='string'||p.length<12||p.length>128||!/[A-Za-z]/.test(p)||!/[0-9]/.test(p))ctx.throw(400,'密码须12至128位，包含字母和数字');return p};
 const actions={
  formSchema:run(async(ctx)=>{ctx.body=await read()}),
  publishForm:run(async(ctx,u)=>{requireAdmin(ctx,u);ctx.body=await serialize(async()=>{
   const book=await read(),p=ctx.action.params.values||{};if(Number(p.version)!==book.current)ctx.throw(409,'设计已变化，请重新读取');
   if(!Array.isArray(p.fields)||p.fields.length<1||p.fields.length>60)ctx.throw(400,'字段数须在1至60之间');
   const old=new Map(book.versions.flatMap(v=>v.fields).map(f=>[f.key,f]));const seen=new Set();const labels=new Set();
   const list=p.fields.map(f=>{
    const key=f.key||'x_'+crypto.randomBytes(6).toString('hex');if(!/^(x_[a-z0-9_]{1,40}|report_title|content|amount|report_date|category|privateAttachmentId)$/.test(key)||seen.has(key))ctx.throw(400,'字段标识重复或无效');seen.add(key);
    const label=String(f.label||'').trim();if(!label||label.length>50||labels.has(label))ctx.throw(400,'字段名称必填且不可重复，最多50字');labels.add(label);
    if(!['text','textarea','number','date','select','multiSelect','boolean','attachment'].includes(f.type))ctx.throw(400,'字段类型无效');
    if(old.has(key)&&old.get(key).type!==f.type)ctx.throw(400,'已发布字段不可变更类型，请停用后新增');
    if(!key.startsWith('x_')&&(!old.has(key)||(!f.deleted&&(f.disabled||(['report_title','amount'].includes(key)&&!f.required)))))ctx.throw(400,'基础字段不可停用，标题和金额必须必填');
    const options=['select','multiSelect'].includes(f.type)?[...new Set((f.options||[]).map(String).map(x=>x.trim()).filter(Boolean))]:[];
    if(['select','multiSelect'].includes(f.type)&&(!options.length||options.length>100||options.some(x=>x.length>100)))ctx.throw(400,'选项须1至100项，每项最多100字');
    if(f.min!=null&&!Number.isFinite(Number(f.min))||f.max!=null&&!Number.isFinite(Number(f.max)))ctx.throw(400,'数值范围无效');
    const min=f.min==null?null:Number(f.min),max=f.max==null?null:Number(f.max);if(min!=null&&max!=null&&min>max)ctx.throw(400,'最小值不能大于最大值');
    return {key,label,type:f.type,required:!!f.required,disabled:!!f.disabled||!!f.deleted,deleted:!!f.deleted,autoNumber:!!f.autoNumber,options,min,max};
   });
   for(const f of old.values()){if(!seen.has(f.key))ctx.throw(400,'历史字段不能删除，可设为停用');}
   // The original category stores stable a/b/c codes; do not relabel its options through an unrelated format.
   const cat=list.find(f=>f.key==='category');cat.options=['自投','其它1','其它2'];
   if(!list.some(f=>!f.disabled))ctx.throw(400,'至少保留一个启用字段');const version=book.current+1;book.versions.push({version,fields:list,publishedAt:new Date().toISOString(),publishedBy:u.id});book.current=version;
   const temp=schemaPath+'.'+crypto.randomUUID();await fs.writeFile(temp,JSON.stringify(book));await fs.rename(temp,schemaPath);await audit(ctx,'publishForm',version,200);return book;
  })}),
  usersList:run(async(ctx,u)=>{requireAdmin(ctx,u);const page=Math.max(1,parseInt(ctx.action.params.page)||1);const {rows,count}=await db.getModel('users').findAndCountAll({attributes:['id','username','nickname','tbDisabled'],order:[['id','ASC']],offset:(page-1)*50,limit:50});ctx.body={users:await Promise.all(rows.map(safeUser)),count,page};}),
  userCreate:run(async(ctx,u)=>{requireAdmin(ctx,u);const p=ctx.action.params.values||{},name=String(p.username||'').trim(),role=p.role||'reporter';if(!/^[A-Za-z][A-Za-z0-9_.-]{2,49}$/.test(name))ctx.throw(400,'账号须3至50位英文、数字或_.-，以字母开头');if(!['reporter','manager'].includes(role))ctx.throw(400,'只可分配填报人或汇总员');const pass=password(ctx);let m;
   try{m=await db.getRepository('users').create({values:{username:name,nickname:String(p.nickname||name).slice(0,100),password:pass,roles:[{name:role}]},context:ctx})}catch(e){if(e.name?.includes('Unique'))ctx.throw(409,'账号已存在');throw e}
   ctx.body=await safeUser(m);await audit(ctx,'userCreate',m.id,200);
  }),
  userUpdate:run(async(ctx,u)=>{requireAdmin(ctx,u);const p=ctx.action.params.values||{},m=await target(ctx,u);if(p.role!=null&&!['reporter','manager'].includes(p.role))ctx.throw(400,'角色无效');if(p.disabled!=null&&typeof p.disabled!=='boolean')ctx.throw(400,'状态无效');await db.sequelize.transaction(async t=>{const values={};if(p.nickname!=null)values.nickname=String(p.nickname).slice(0,100);if(p.disabled!=null)values.tbDisabled=p.disabled;if(p.disabled===true||p.role!=null)values.tbTokensValidAfter=Math.floor(Date.now()/1000);await m.update(values,{transaction:t,context:ctx});if(p.role)await m.setRoles([p.role],{transaction:t});});ctx.body=await safeUser(m);await audit(ctx,'userUpdate',m.id,200);}),
  userPassword:run(async(ctx,u)=>{requireAdmin(ctx,u);const m=await target(ctx,u),pass=password(ctx);await m.update({password:pass,tbTokensValidAfter:Math.floor(Date.now()/1000),passwordChangeTz:Date.now()},{context:ctx});ctx.body={ok:true};await audit(ctx,'userPassword',m.id,200);}),
  exportTable:run(async(ctx,u)=>{if(!u.manager)ctx.throw(403);const count=await db.getModel('monthly_report').count();if(count>10000)ctx.throw(409,'超过一万条，请分批导出');const rows=await db.getModel('monthly_report').findAll({order:[['id','ASC']]});const users=await db.getModel('users').findAll({attributes:['id','nickname','username']});const names=new Map(users.map(u=>[String(u.id),u.nickname||u.username]));const book=await read();const list=book.versions.find(v=>v.version===book.current).fields.filter(f=>!f.deleted&&!f.disabled);const wb=new ExcelJS.Workbook(),ws=wb.addWorksheet('填报总表');ws.addRow([...list.map(f=>f.label),'填报人','最新填报时间','表单版本']);let serial=0;for(const m of rows){serial++;const r=m.get({plain:true});ws.addRow([...list.map(f=>{let v=f.autoNumber?serial:f.key.startsWith('x_')?r.extraData?.[f.key]:r[f.key];if(f.key==='category')v={a:'自投',b:'其它1',c:'其它2'}[v]||v;return Array.isArray(v)?v.join('、'):v==null?'':typeof v==='object'?String(v):v} ),names.get(String(r.createdById))||'已删除账号',r.updatedAt?new Date(r.updatedAt).toLocaleString('zh-CN',{timeZone:'Asia/Shanghai',hour12:false}):'',r.formVersion||1]);}ctx.body=Buffer.from(await wb.xlsx.writeBuffer());ctx.type='application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';ctx.set('Content-Disposition',"attachment; filename*=UTF-8''"+encodeURIComponent('填报总表.xlsx'));ctx.set('Cache-Control','no-store');await audit(ctx,'exportTable',rows.length,200);})
 };
 const activeBase=async p=>{const book=await read();const v=book.versions.find(v=>v.version===Number(p.formVersion||book.current));return new Set((v?.fields||[]).filter(f=>!f.disabled).map(f=>f.key));};return {actions,validate,userState,activeBase};
};
