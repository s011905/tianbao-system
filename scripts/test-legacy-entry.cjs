'use strict';const assert=require('assert'),crypto=require('crypto');const native='http://127.0.0.1:13000',gateway='http://gateway:8080';let checks=[],fixtures=[],admin;
async function call(name,url,{token,body,code=200,cookie}={}){const r=await fetch(url,{redirect:'manual',method:body?'POST':'GET',headers:{Origin:new URL(url).origin,...(token?{Authorization:'Bearer '+token}:{}),...(body?{'Content-Type':'application/json'}:{}),...(cookie?{Cookie:cookie}:{})},body:body?JSON.stringify(body):undefined});checks.push({name,status:r.status,expected:code,pass:r.status===code});assert.equal(r.status,code,name+': '+await r.clone().text());return r;}
async function json(name,p,options){return (await (await call(name,native+'/api/'+p,options)).json()).data;}
(async()=>{admin=(await json('admin login','auth:signIn',{body:{account:process.env.INIT_ROOT_USERNAME,password:process.env.INIT_ROOT_PASSWORD}})).token;
 const pass='Q8!'+crypto.randomBytes(12).toString('hex'),suffix=crypto.randomBytes(4).toString('hex');const tokens={};
 for(const role of ['reporter','manager']){const user=await json('create '+role,'tianbao:userCreate',{token:admin,body:{username:'qa_legacy_'+role+'_'+suffix,nickname:'入口验收',role,password:pass}});fixtures.push(user.id);tokens[role]=(await json('login '+role,'auth:signIn',{body:{account:user.username,password:pass}})).token;}
 const r=await call('native admin redirects',native+'/admin',{code:302});assert.equal(r.headers.get('location'),'/api/tianbao-portal');
 await call('nested legacy path redirects',native+'/admin/legacy-test',{code:302});
 await call('fake admin cookie rejected',native+'/admin',{cookie:'tb-platform-admin=fake',code:302});
 await call('reporter routes denied',native+'/api/desktopRoutes:list',{token:tokens.reporter,code:403});
 await call('manager schema denied',native+'/api/uiSchemas:getJsonSchema?filterByTk=legacy-test',{token:tokens.manager,code:403});
 await call('reporter cannot open platform',native+'/api/tianbao:openPlatformAdmin',{token:tokens.reporter,body:{},code:403});
 await call('manager cannot open platform',native+'/api/tianbao:openPlatformAdmin',{token:tokens.manager,body:{},code:403});
 await call('admin native routes preserved',native+'/api/desktopRoutes:list',{token:admin});
 await call('reporter new portal session',gateway+'/api/tianbao:session',{token:tokens.reporter});
 await call('reporter business list preserved',gateway+'/api/monthly_report:list',{token:tokens.reporter});
 const gate=await call('admin explicitly opens native UI',gateway+'/api/tianbao:openPlatformAdmin',{token:admin,body:{}});const cookie=gate.headers.get('set-cookie').split(';')[0];const target=(await gate.json()).data.url;assert(target.includes(String(process.env.TIANBAO_ADMIN_PORT||13000)),'management port');
 await call('admin native HTML allowed',native+'/admin',{cookie});
 await call('public gateway blocks native UI',gateway+'/admin',{code:404});
 console.log(JSON.stringify({passed:true,checks}));
})().catch(e=>{console.error(JSON.stringify({passed:false,error:e.message,checks}));process.exitCode=1}).finally(async()=>{for(const id of fixtures){try{await json('disable fixture','tianbao:userUpdate',{token:admin,body:{id,disabled:true}})}catch{process.exitCode=1}}});
