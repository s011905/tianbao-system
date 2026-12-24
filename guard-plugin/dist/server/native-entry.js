'use strict';
const {Gateway}=require('@nocobase/server/lib/gateway');
module.exports=(plugin,gates)=>{
 if(Gateway.tianbaoNativeGateHandler)Gateway.unregisterRequestHandler(Gateway.tianbaoNativeGateHandler);
 const handler=async(req,res)=>{
  const pathname=new URL(req.url,'http://localhost').pathname;
  if(!/^\/admin(?:\/|$)/.test(pathname))return false;
  try{
   const nonce=String(req.headers.cookie||'').split(';').map(x=>x.trim()).find(x=>x.startsWith('tb-platform-admin='))?.slice('tb-platform-admin='.length);
   const gate=gates.get(nonce);let allowed=false;
   if(gate&&gate.expires>Date.now()){
    const account=await plugin.app.db.getModel('users').findByPk(gate.id);
    allowed=account&&!account.tbDisabled&&(await account.getRoles()).some(r=>['root','admin'].includes(r.name));
   }
   if(allowed)return false;
   res.statusCode=302;res.setHeader('Cache-Control','no-store');res.setHeader('Location','/api/tianbao-portal');res.end();return true;
  }catch{
   res.statusCode=503;res.setHeader('Cache-Control','no-store');res.end('管理入口校验暂不可用，请从填报页面重试。');return true;
  }
 };
 Gateway.tianbaoNativeGateHandler=handler;Gateway.registerRequestHandler(handler);
};
