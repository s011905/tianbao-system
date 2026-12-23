const crypto=require('crypto'),fs=require('fs/promises');const base='http://gateway:8080/api';let checks=[];
async function req(name,p,{token,body,code=200,raw=false}={}){const r=await fetch(base+'/'+p,{method:body?'POST':'GET',headers:{Origin:'http://gateway:8080',...(token?{Authorization:'Bearer '+token}:{}),...(body&&! (body instanceof FormData)?{'Content-Type':'application/json'}:{})},body:body?(body instanceof FormData?body:JSON.stringify(body)):undefined});checks.push({name,expected:code,status:r.status,pass:r.status===code});if(r.status!==code)throw Error(name+' expected '+code+' got '+r.status+' '+await r.text());return raw?r:await r.json();}
async function login(name,password){return (await req('login '+name,'auth:signIn',{body:{account:name,password}})).data.token;}
(async()=>{const admin=await login(process.env.INIT_ROOT_USERNAME,process.env.INIT_ROOT_PASSWORD),suffix=crypto.randomBytes(4).toString('hex'),pass='T9!'+crypto.randomBytes(12).toString('hex');const a=await req('create A','tianbao:userCreate',{token:admin,body:{username:'qa_a_'+suffix,nickname:'验收A',role:'reporter',password:pass}});const b=await req('create B','tianbao:userCreate',{token:admin,body:{username:'qa_b_'+suffix,nickname:'验收B',role:'reporter',password:pass}});const ta=await login(a.data.username,pass),tb=await login(b.data.username,pass);
 const schema=(await req('schema','tianbao:formSchema',{token:ta})).data;
 await req('deny reporter users','tianbao:usersList',{token:ta,code:403});
 await req('deny reporter publish','tianbao:publishForm',{token:ta,body:{version:schema.current,fields:schema.versions.at(-1).fields},code:403});
 const form=new FormData();form.append('file',new Blob(['private acceptance '+suffix]),'qa.txt');const file=(await req('upload','report_files:create',{token:ta,body:form})).data;
 const data={x_project:'QA '+suffix,x_profession:'港航',x_amount:12,x_date:'2026-11-12'};
 const record=(await req('save','tianbao:save',{token:ta,body:{formVersion:schema.current,extraData:data,privateAttachmentId:file.id,category:'a'}})).data;
 const own=(await req('A list','monthly_report:list',{token:ta})).data;const others=(await req('B list','monthly_report:list',{token:tb})).data;
 if(!own.some(r=>r.id===record.id)||others.some(r=>r.id===record.id))throw Error('Row isolation failed');
 await req('deny B delete','tianbao:deleteRecord?filterByTk='+record.id,{token:tb,body:{version:record.version},code:403});
 const download=await req('owner download','../files/main/main/report_files/'+file.id,{token:ta,raw:true});if(await download.text()!=='private acceptance '+suffix)throw Error('File content mismatch');
 await req('deny B download','../files/main/main/report_files/'+file.id,{token:tb,code:404,raw:true});
 const submitted=(await req('submit','tianbao:submit?filterByTk='+record.id,{token:ta,body:{version:record.version}})).data;
 await req('deny submitted delete','tianbao:deleteRecord?filterByTk='+record.id,{token:admin,body:{version:submitted.version},code:409});
 const returned=(await req('return','tianbao:returnForCorrection?filterByTk='+record.id,{token:admin,body:{reason:'QA return'}})).data;
 const exportResponse=await req('export','tianbao:exportTable',{token:admin,raw:true});const bytes=Buffer.from(await exportResponse.arrayBuffer());if(bytes.subarray(0,2).toString()!=='PK')throw Error('Invalid XLSX');
 // Test fixtures are deliberately retained. Disable accounts so no shared test login remains active.
 for(const user of [a.data,b.data])await req('disable fixture','tianbao:userUpdate',{token:admin,body:{id:user.id,disabled:true}});
 await req('revoked token','tianbao:session',{token:ta,code:403});
 const report={passed:true,checks,fixtureRecordId:record.id,fixturesRetained:true};await fs.mkdir('/app/nocobase/storage/tianbao-guard',{recursive:true});await fs.writeFile('/app/nocobase/storage/tianbao-guard/acceptance.json',JSON.stringify(report,null,2));console.log(JSON.stringify(report));
})().catch(e=>{console.error(JSON.stringify({passed:false,message:e.message,checks}));process.exit(1)});
