<script setup lang="ts">
import {computed} from 'vue'
import regions from './regions.json'
const props=defineProps<{modelValue?:string;required?:boolean}>(),emit=defineEmits(['update:modelValue'])
const selected=computed(()=>String(props.modelValue||'').split(' / '))
const entries=(list:Record<string,string>)=>Object.entries(list)
const provinceCode=computed(()=>entries(regions.province_list).find(([,n])=>n===selected.value[0])?.[0]||'')
const cities=computed(()=>entries(regions.city_list).filter(([code])=>provinceCode.value&&code.slice(0,2)===provinceCode.value.slice(0,2)))
const cityCode=computed(()=>cities.value.find(([,n])=>n===selected.value[1])?.[0]||'')
const counties=computed(()=>entries(regions.county_list).filter(([code])=>cityCode.value&&code.slice(0,4)===cityCode.value.slice(0,4)))
function change(level:number,event:Event){const parts=selected.value.slice(0,level);parts[level]=(event.target as HTMLSelectElement).value;emit('update:modelValue',parts.join(' / '))}
</script>
<template><div class="location-picker">
<select aria-label="省份" :required="required" :value="selected[0]||''" @change="change(0,$event)"><option value="">请选择省份</option><option v-for="[code,name] in entries(regions.province_list)" :key="code">{{name}}</option></select>
<select aria-label="城市" :required="required||!!selected[0]" :disabled="!provinceCode" :value="selected[1]||''" @change="change(1,$event)"><option value="">请选择城市</option><option v-for="[code,name] in cities" :key="code">{{name}}</option></select>
<select aria-label="区县" :required="required||!!selected[0]" :disabled="!cityCode" :value="selected[2]||''" @change="change(2,$event)"><option value="">请选择区县</option><option v-for="[code,name] in counties" :key="code">{{name}}</option></select>
</div></template>
<style scoped>.location-picker{display:flex;gap:8px;flex-wrap:wrap}.location-picker select{flex:1;min-width:130px}</style>
