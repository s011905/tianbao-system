<script setup lang="ts">
import {type Field,api,task} from './api'
import LocationPicker from './LocationPicker.vue'
const props=defineProps<{fields:Field[];modelValue:Record<string,any>}>(),emit=defineEmits(['update:modelValue'])
function set(key:string,value:any){emit('update:modelValue',{...props.modelValue,[key]:value})}
function input(f:Field,e:Event){const value=(e.target as HTMLInputElement).value;set(f.key,f.type==='number'&&value!==''?Number(value):value)}
function upload(f:Field,e:Event){const file=(e.target as HTMLInputElement).files?.[0];if(!file)return;task(async()=>{const data=new FormData();data.append('file',file);set(f.key,(await api('upload',data)).id)})}
</script>
<template><div class="grid"><label v-for="f in fields" :key="f.key"><span>{{f.label}}{{f.required?' *':''}}</span>
<LocationPicker v-if="f.type==='location'" :model-value="modelValue[f.key]" :required="f.required" @update:model-value="set(f.key,$event)"/>
<input v-else-if="f.type==='attachment'" type="file" :required="f.required&&!modelValue[f.key]" @change="upload(f,$event)">
<input v-else-if="f.type==='serial'" readonly value="系统自动生成">
<textarea v-else-if="f.type==='textarea'" :value="modelValue[f.key]" :required="f.required" @input="input(f,$event)"/>
<select v-else-if="f.type==='select'" :value="modelValue[f.key]||''" :required="f.required" @change="input(f,$event)"><option value="">请选择</option><option v-for="o in f.options">{{o}}</option></select>
<select v-else-if="f.type==='boolean'" :value="modelValue[f.key]==null?'':String(modelValue[f.key])" :required="f.required" @change="set(f.key,($event.target as HTMLSelectElement).value==='true')"><option value="">请选择</option><option value="true">是</option><option value="false">否</option></select>
<div v-else-if="f.type==='multiSelect'"><label v-for="o in f.options"><input type="checkbox" :checked="(modelValue[f.key]||[]).includes(o)" @change="set(f.key,($event.target as HTMLInputElement).checked?[...(modelValue[f.key]||[]),o]:(modelValue[f.key]||[]).filter((v:string)=>v!==o))">{{o}}</label></div>
<input v-else :type="f.type==='date'?'date':f.type==='number'?'number':'text'" :required="f.required" :value="modelValue[f.key]" :min="f.min??undefined" :max="f.max??undefined" step="any" @input="input(f,$event)">
</label></div></template>
