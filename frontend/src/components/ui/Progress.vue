<script setup lang="ts">
import { computed } from 'vue'
import { ProgressRoot, ProgressIndicator } from 'reka-ui'
const props = withDefaults(defineProps<{ value: number | null; max: number; label?: string }>(), { label: '识别进度' })
const percent = computed(() => Math.min(100,Math.max(0,(props.value ?? 0) / Math.max(1,props.max) * 100)))
</script>
<template><ProgressRoot class="ui-progress" :model-value="value" :max="max" :aria-label="label"><ProgressIndicator class="ui-progress-indicator" :style="value === null ? undefined : {transform:`translateX(-${100-percent}%)`}" /></ProgressRoot></template>
<style>.ui-progress{height:5px;border-radius:8px;background:#ece8f4;overflow:hidden;min-width:0}.ui-progress-indicator{height:100%;width:100%;background:var(--purple);transition:transform .2s}.ui-progress[data-state="indeterminate"] .ui-progress-indicator{width:35%;animation:progress-pulse 1.3s ease-in-out infinite}@keyframes progress-pulse{from{transform:translateX(-100%)}to{transform:translateX(385%)}}@media(prefers-reduced-motion:reduce){.ui-progress[data-state="indeterminate"] .ui-progress-indicator{animation:none;transform:translateX(90%)}}</style>
