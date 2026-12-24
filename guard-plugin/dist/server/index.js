'use strict';
const { Plugin } = require('@nocobase/server');
const fs = require('node:fs/promises');
const path = require('node:path');
const { S3Client, GetObjectCommand } = require(require.resolve('@aws-sdk/client-s3',{paths:[path.dirname(require.resolve('@nocobase/plugin-file-manager'))]}));
const crypto = require('node:crypto');
class TianbaoGuard extends Plugin {
  async load() {
    this.dir = path.resolve('storage/tianbao-guard');
    await fs.mkdir(this.dir,{recursive:true});
    let extensions;
    const platformGates=new Map();require('./native-entry')(this,platformGates);
    const audit = async (ctx, action, target, result) => {
      ctx.state.tianbaoRequestId ||= crypto.randomUUID();
      await fs.appendFile(path.join(this.dir,'audit.jsonl'),JSON.stringify({time:new Date().toISOString(),userId:ctx.state.currentUser?.id||null,action,target:String(target||''),result,requestId:ctx.state.tianbaoRequestId})+'\n');
    };
    const identity = async ctx => {
      const user=ctx.state.currentUser;
      if(!user) ctx.throw(401,'请先登录');
      const account=await this.app.db.getModel('users').findByPk(user.id);
      if(!account)ctx.throw(401,'账号不可用');
      if(extensions)await extensions.userState(ctx);
      const roles=await account.getRoles();
      const names=roles.map(r=>r.name);
      const manager=names.some(n=>['root','admin','manager'].includes(n));
      if(!manager&&!names.includes('reporter'))ctx.throw(403,'无填报权限');
      const role=['root','admin','manager','reporter'].find(n=>names.includes(n));
      if(!role)ctx.throw(403,'缺少可用业务角色');
      return {id:String(user.id),manager,role,accountAdmin:names.some(n=>['root','admin'].includes(n))};
    };
    const settings = async () => {
      try{return JSON.parse(await fs.readFile(path.join(this.dir,'settings.json'),'utf8'))}catch(e){if(e.code==='ENOENT')return {deadline:null};throw e}
    };
    const notClosed=async ctx=>{const s=await settings();if(s.deadline&&Date.now()>=Date.parse(s.deadline))ctx.throw(409,'填报已截止，请联系管理员');};
    const model=()=>this.app.db.getModel('monthly_report');
    const canEdit=(row,u)=>u.id===String(row.createdById)&&['draft','returned'].includes(row.status||'draft');
    const validateFile=async(ctx,id,u)=>{
      if(id==null||id==='')return null;
      if(!/^\d+$/.test(String(id)))ctx.throw(400,'附件编号无效');
      const file=await this.app.db.getModel('report_files').findByPk(id);
      if(!file||String(file.createdById)!==u.id||!file.storageId)ctx.throw(403,'只能关联本人上传的有效文件');
      return Number(file.id);
    };
    const fields=async(ctx,values,u)=>{
      const active=await extensions.activeBase(values);values={...values};const previous=values.id?await model().findByPk(values.id):null;for(const k of ['report_title','content','amount','category','report_date','privateAttachmentId'])if(!active.has(k))values[k]=previous?.[k]??null;const title=String(values.report_title||'').trim();
      if(active.has('report_title')&&(!title||title.length>200))ctx.throw(400,'填报标题必填，最多200字');
      const content=String(values.content||'');if(content.length>10000)ctx.throw(400,'内容最多10000字');
      const amount=Number(values.amount);if(!Number.isFinite(amount)||amount<0||amount>1e12)ctx.throw(400,'金额需为0至1万亿元的数字');
      const category=values.category||null;if(category&&!['a','b','c'].includes(category))ctx.throw(400,'类别无效');
      const date=values.report_date?new Date(values.report_date):null;if(date&&isNaN(date.getTime()))ctx.throw(400,'日期无效');
      return {report_title:title,content,amount,category,report_date:date,privateAttachmentId:await validateFile(ctx,values.privateAttachmentId,u),...await extensions.validate(ctx,values,u)};
    };
    const locked=async(ctx,fn)=>this.app.db.sequelize.transaction(async t=>{
      const id=ctx.action.params.filterByTk||ctx.action.params.values?.id;
      if(!/^\d+$/.test(String(id)))ctx.throw(400,'记录编号无效');
      const row=await model().findByPk(id,{transaction:t,lock:t.LOCK.UPDATE});
      if(!row)ctx.throw(404,'记录不存在');
      return fn(row,t);
    });
    const run=fn=>async(ctx,next)=>{
      try { const u=await identity(ctx); await fn(ctx,u); }
      catch(e){await audit(ctx,ctx.action.actionName,ctx.action.params.filterByTk,e.status||500);throw e;}
      await next();
    };
    extensions=require('./admin-features')(this,{audit,identity,run,validateFile});
    this.app.resourcer.define({name:'tianbao',actions:{
      ...extensions.actions,
      openPlatformAdmin:run(async(ctx,u)=>{
        if(!u.accountAdmin)ctx.throw(403,'仅系统管理员可进入平台后台');
        for(const [key,value] of platformGates)if(value.expires<Date.now())platformGates.delete(key);
        const nonce=crypto.randomBytes(32).toString('hex');platformGates.set(nonce,{id:u.id,expires:Date.now()+30*60*1000});
        ctx.cookies.set('tb-platform-admin',nonce,{httpOnly:true,sameSite:'strict',path:'/admin',signed:false,overwrite:true,secure:ctx.secure,maxAge:30*60*1000});
        ctx.set('Cache-Control','no-store');ctx.body={url:'http://127.0.0.1:'+(process.env.TIANBAO_ADMIN_PORT||13000)+'/admin'};
      }),
      deleteRecord:run(async(ctx,u)=>{if(u.manager&&!u.accountAdmin)ctx.throw(403);if(!u.accountAdmin)await notClosed(ctx);const id=await locked(ctx,async(row,t)=>{if(!['draft','returned'].includes(row.status||'draft'))ctx.throw(409,'已提交记录须先退回');if(!u.accountAdmin&&!canEdit(row,u))ctx.throw(403,'只能删除本人草稿或退回记录');if(Number(ctx.action.params.values?.version)!==Number(row.version||0))ctx.throw(409,'记录已变化，请刷新');const id=row.id;await row.destroy({transaction:t,context:ctx});return id;});ctx.body={ok:true,id};await audit(ctx,'deleteRecord',id,200);}),
      session:run(async(ctx,u)=>{ctx.body={id:u.id,manager:u.manager,role:u.role,accountAdmin:u.accountAdmin,...await settings()};}),
      save:run(async(ctx,u)=>{
        if(u.manager)ctx.throw(403,'汇总员不能代填');await notClosed(ctx);
        const p=ctx.action.params.values||{};const values=await fields(ctx,p,u);
        if(p.id){ctx.body=await locked(ctx,async(row,t)=>{if(!canEdit(row,u))ctx.throw(409,'无权修改或记录已锁定');if(Number(p.version)!==Number(row.version||0))ctx.throw(409,'记录已变化，请刷新');await row.update({...values,version:Number(row.version||0)+1,updatedById:Number(u.id)},{transaction:t,context:ctx});return row;});}
        else{ctx.body=await model().create({...values,status:'draft',version:1,createdById:Number(u.id),updatedById:Number(u.id)},{context:ctx});}
        await audit(ctx,'save',ctx.body.id,200);
      }),
      submit:run(async(ctx,u)=>{
        await notClosed(ctx);ctx.body=await locked(ctx,async(row,t)=>{
          if(!canEdit(row,u))ctx.throw(409,'只能提交本人草稿或退回记录');
          await fields(ctx,row.get({plain:true}),u);
          if(Number(ctx.action.params.values?.version)!==Number(row.version||0))ctx.throw(409,'版本冲突，请刷新');
          await row.update({status:'submitted',submittedAt:new Date(),version:Number(row.version||0)+1,updatedById:Number(u.id)},{transaction:t,context:ctx});return row;
        });await audit(ctx,'submit',ctx.body.id,200);
      }),
      returnForCorrection:run(async(ctx,u)=>{
        if(!u.manager)ctx.throw(403,'仅汇总员可退回');
        const reason=String(ctx.action.params.values?.reason||'').trim();if(!reason||reason.length>1000)ctx.throw(400,'退回原因必填，最多1000字');
        ctx.body=await locked(ctx,async(row,t)=>{if(row.status!=='submitted')ctx.throw(409,'仅可退回已提交记录');await row.update({status:'returned',returnReason:reason,version:Number(row.version||0)+1,updatedById:Number(u.id)},{transaction:t,context:ctx});return row;});
        await audit(ctx,'returnForCorrection',ctx.body.id,200);
      }),
      deadline:run(async(ctx,u)=>{
        if(!u.manager)ctx.throw(403);const value=ctx.action.params.values?.deadline;
        const d=value?new Date(value):null;if(d&&isNaN(d.getTime()))ctx.throw(400,'截止时间无效');
        const config={deadline:d?d.toISOString():null};const tmp=path.join(this.dir,crypto.randomUUID()+'.tmp');
        await fs.writeFile(tmp,JSON.stringify(config));await fs.rename(tmp,path.join(this.dir,'settings.json'));
        await audit(ctx,'deadline',config.deadline||'none',200);ctx.body=config;
      }),
      audit:run(async(ctx,u)=>{if(!u.manager)ctx.throw(403);let s='';try{s=await fs.readFile(path.join(this.dir,'audit.jsonl'),'utf8')}catch(e){if(e.code!=='ENOENT')throw e}ctx.body=s.trim().split('\n').filter(Boolean).slice(-200).map(v=>JSON.parse(v));})
    }});
    this.app.acl.allow('tianbao',['openPlatformAdmin','session','save','deleteRecord','submit','returnForCorrection','deadline','audit',...Object.keys(extensions.actions)],'loggedIn');
    // Intercept direct CRUD as well as the enhanced page: UI visibility is not a security boundary.
    this.app.resourcer.use(async(ctx,next)=>{
      const {resourceName:r,actionName:a}=ctx.action;
      if(ctx.state.currentUser)await extensions.userState(ctx);
      if(/^(desktopRoutes|uiSchemas|uiSchemaTemplates|uiSchemaTreePath)(\.|$)/.test(r)){
        const u=await identity(ctx);if(!u.accountAdmin){await audit(ctx,'legacyPageDenied',r,403);ctx.throw(403,'旧页面已停用，请从 /api/tianbao-portal 填报');}
      }
      if(/^(monthly_report|report_files|attachments)\./.test(r)&&!['list','get'].includes(a)){
        await audit(ctx,r+':'+a,'',403);ctx.throw(403,'禁止通过关联接口绕过受控操作');
      }
      if(!['monthly_report','report_files','attachments'].includes(r))return next();
      try{
        const u=await identity(ctx);
        if(['report_files','attachments'].includes(r)){
          if(!['list','get','getFile','create','upload'].includes(a))ctx.throw(403,'不支持的文件操作');
          if(['create','upload'].includes(a)&&!ctx.request.is('multipart/*'))ctx.throw(400,'仅接受真实文件上传，禁止伪造文件元数据');
          if(['update','destroy','set','add','remove'].includes(a))ctx.throw(403,'禁止修改或删除文件元数据');
          if(a==='getFile'){
            const id=ctx.state.fileAccess?.id||ctx.action.params.filterByTk;
            if(!/^\d+$/.test(String(id)))ctx.throw(404);
            const f=await this.app.db.getModel(r).findByPk(id);
            if(!f||(!u.manager&&String(f.createdById)!==u.id)||!f.storageId)ctx.throw(404,'文件不存在');
            const fm=this.app.pm.get('file-manager');const storage=fm.storagesCache.get(f.storageId);
            if(!storage||storage.type!=='s3')ctx.throw(409,'当前仅支持受控S3下载');
            const {accessKeyId,secretAccessKey,...o}=storage.options;
            const client=new S3Client({...o,forcePathStyle:true,credentials:{accessKeyId,secretAccessKey}});
            const key=[f.path,f.filename].filter(Boolean).join('/').replace(/^\/+/, '');
            let data;try{data=await client.send(new GetObjectCommand({Bucket:o.bucket,Key:key}));}catch(e){await audit(ctx,'download',r+':'+id,502);ctx.throw(502,'文件存储暂不可用');}
            ctx.set('Cache-Control','private, no-store');ctx.set('X-Content-Type-Options','nosniff');ctx.set('Content-Security-Policy',"sandbox; default-src 'none'");
            ctx.set('Content-Disposition',"attachment; filename*=UTF-8''"+encodeURIComponent((f.title||'file')+(f.extname||'')));
            ctx.type='application/octet-stream';ctx.body=data.Body;ctx.status=200;
            await audit(ctx,'download',r+':'+id,200);return;
          }
        }
        if(r==='monthly_report'){
          if(!['list','get','count','export','create'].includes(a))ctx.throw(403,'不支持的填报操作');
          if(['update','destroy','set','add','remove','bulkUpdate','bulkDestroy'].includes(a))ctx.throw(403,'请使用受控保存、提交或退回操作');
          if(a==='create'){
            if(u.manager)ctx.throw(403,'汇总员不能代填');await notClosed(ctx);
            const values=await fields(ctx,{...ctx.action.params.values,id:undefined},u);
            ctx.action.params.values={...values,status:'draft',version:1,createdById:Number(u.id),updatedById:Number(u.id)};
          }
        }
        await next();
        await audit(ctx,r+':'+a,ctx.action.params.filterByTk,ctx.status||200);
      }catch(e){await audit(ctx,r+':'+a,ctx.action.params.filterByTk,e.status||500);throw e;}
    },{tag:'tianbaoGuard',after:'auth',before:'createMiddleware'});
    this.app.use(async(ctx,next)=>{
      if(/^\/admin(?:\/|$)/.test(ctx.path)){
        const gate=platformGates.get(ctx.cookies.get('tb-platform-admin',{signed:false}));let allowed=false;
        if(gate&&gate.expires>Date.now()){
          const account=await this.app.db.getModel('users').findByPk(gate.id);
          allowed=account&&!account.tbDisabled&&(await account.getRoles()).some(role=>['root','admin'].includes(role.name));
        }
        if(!allowed){ctx.set('Cache-Control','no-store');ctx.redirect('/api/tianbao-portal');return;}
      }
      if(['/tianbao','/tianbao/','/api/tianbao-portal','/api/tianbao-admin.js'].includes(ctx.path)){
        ctx.withoutDataWrapping=true;
        ctx.set('Cache-Control','no-store');ctx.set('X-Content-Type-Options','nosniff');
        ctx.type=ctx.path.endsWith('.js')?'application/javascript':'text/html';ctx.body=await fs.readFile(path.join(__dirname,ctx.path.endsWith('.js')?'admin-ui.js':'portal.html'),'utf8');return;
      }
      await next();
    },{tag:'tianbaoPortal',before:'dataSource'});
  }
}
Object.defineProperty(module.exports,'__esModule',{value:true});
module.exports.default=TianbaoGuard;

