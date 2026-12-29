<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import { X } from 'lucide-vue-next'
import { busy, error } from './api'
defineProps<{ title: string; wide?: boolean }>()
const emit = defineEmits(['close'])
function close() {
  if (!busy.value) {
    error.value = ''
    emit('close')
  }
}
function escape(e: KeyboardEvent) {
  if (e.key === 'Escape') close()
}
onMounted(() => {
  document.addEventListener('keydown', escape)
  document.body.style.overflow = 'hidden'
})
onUnmounted(() => {
  document.removeEventListener('keydown', escape)
  document.body.style.overflow = ''
})
</script>
<template>
  <div class="shade">
    <section class="modal" role="dialog" aria-modal="true" :aria-label="title" :class="{ wide }">
      <header>
        <h2>{{ title }}</h2>
        <button class="icon" aria-label="关闭" type="button" @click="close"><X /></button>
      </header>
      <slot />
    </section>
  </div>
</template>
