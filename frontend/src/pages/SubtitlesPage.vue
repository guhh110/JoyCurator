<script setup lang="ts">
import SubtitleWorkflow from '../features/subtitles/SubtitleWorkflow.vue'
import PageHeader from '../components/ui/PageHeader.vue'
</script>
<template><section class="subtitle-page"><PageHeader title="字幕刮削"><template #actions><RouterLink class="button small" to="/settings?section=subtitles">字幕源配置</RouterLink><RouterLink class="button small" to="/subtitles/records">查看记录</RouterLink></template></PageHeader><SubtitleWorkflow /></section></template>
<style scoped>.subtitle-page>:deep(.shared-page-heading){margin-bottom:20px}</style>
