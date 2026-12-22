<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
const props = defineProps<{ text: string }>()
const paragraph = ref<HTMLParagraphElement>(), expanded = ref(false), overflowing = ref(false)
function measure() { if (!expanded.value) overflowing.value = paragraph.value!.scrollHeight > paragraph.value!.clientHeight + 1 }
onMounted(() => {
  const observer = new ResizeObserver(measure)
  observer.observe(paragraph.value!)
  measure()
  onBeforeUnmount(() => observer.disconnect())
})
watch(() => props.text, async () => { expanded.value = false; await nextTick(); measure() })
</script>
<template><div class="subtitle-release"><p ref="paragraph" :class="{expanded}">{{ text }}</p><button v-if="overflowing" :aria-expanded="expanded" @click.stop="expanded=!expanded">{{ expanded?'收起':'展开' }}</button></div></template>
<style scoped>
.subtitle-release{display:flex;align-items:flex-end;gap:12px;min-width:0}.subtitle-release p{display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;overflow:hidden;color:var(--muted);font-size:13px;line-height:1.85;overflow-wrap:anywhere;margin:0;flex:1;min-width:0}.subtitle-release p.expanded{-webkit-line-clamp:unset}.subtitle-release button{flex:none;background:none;border:0;padding:0;color:var(--purple-dark);font-size:12px;cursor:pointer;line-height:1.8}
</style>
