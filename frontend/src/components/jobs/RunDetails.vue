<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Undo2 } from '@lucide/vue'
import Modal from '../Modal.vue'
import QueryState from '../ui/QueryState.vue'
import EliText from '../ui/EliText.vue'
import { useRuntime } from '../../app/runtime'
import {
  date,
  operationNeedsAttention,
  operationTiming,
  kindNames,
  modeNames,
  states,
} from '../../features/records/presentation'
const runtime = useRuntime()
const {
  detailId,
  detailTitle,
  detailQuery,
  undoing,
  actionBusy: busy,
  recordAction,
} = runtime
const detail = computed(() => detailQuery.data.value)
const onlyIssues = ref(false)
watch(detailId, () => { onlyIssues.value = false })
const issues = computed(() => detail.value?.ops?.filter(op => operationNeedsAttention(op, detail.value!.state)) ?? [])
const operations = computed(() => onlyIssues.value ? issues.value : detail.value?.ops ?? [])
</script>
<template>
  <Modal
    v-if="detailId"
    :title="detail?.title || detailTitle"
    :class="{ 'subtitle-run-modal': detail?.purpose === 'subtitle' }"
    wide
    @close="detailId = ''"
    ><QueryState
      :loading="detailQuery.isPending.value"
      :error="detailQuery.error.value"
      @retry="detailQuery.refetch()"
      ><template v-if="detail"
        ><div class="preview-summary" :class="{ 'subtitle-detail-summary': detail.purpose === 'subtitle' }">
          <span class="state-pill" :class="detail.state">{{
            states[detail.state]
          }}</span
          ><span>{{ modeNames[detail.mode] }}</span
          ><span>{{ date(detail.created) }}</span
          ><span>{{ detail.completed }}/{{ detail.total }} 项</span>
        </div>
        <p v-if="detail.error" class="notice error preserve-lines">
          {{ detail.error }}
        </p>
        <label class="operation-filter"><input v-model="onlyIssues" type="checkbox" />只看异常项（{{ issues.length }}）</label>
        <p v-if="onlyIssues && !operations.length" class="muted">没有异常操作。</p>
        <div class="operation-list" :class="{ 'subtitle-operation-list': detail.purpose === 'subtitle' }">
          <article v-for="(op, index) in operations" :key="index">
            <span class="operation-kind">{{ kindNames[op.kind] }}</span>
            <div>
              <code><EliText :text="op.target" ellipsis="start" /></code>
              <p v-if="op.error" class="danger">{{ op.error }}</p>
            </div>
            <span
              class="tiny operation-result"
              :class="op.status === 'completed' ? 'green' : 'muted'"
              >{{ states[op.status] || op.status }}<template v-if="op.durationMs != null"> · {{ operationTiming(op) }}</template></span
            >
          </article>
        </div></template
      ></QueryState
    ><template v-if="detail" #footer
      ><span class="muted tiny">{{
        detail.purpose === 'organize'
          ? '整理撤销核对文件身份和大小，不扫描视频内容'
          : '文件变化时会停止操作'
      }}</span>
      <div class="footer-buttons">
        <button v-if="['queued', 'running'].includes(detail.state)" class="button" :disabled="busy" @click="recordAction(detail, 'cancel')">取消任务</button>
        <button
          v-if="
            ['failed', 'interrupted', 'cancelled'].includes(detail.state) &&
            !detail.undo
          "
          class="button"
          :disabled="busy"
          @click="recordAction(detail, 'retry')"
        >
          重试未完成项</button
        ><button
          v-if="
            !['undone', 'running', 'queued'].includes(detail.state) &&
            !(
              detail.purpose === 'organize' &&
              detail.ops?.some((op) =>
                ['preparing', 'staged', 'published', 'cleanup', 'undoing', 'manual_review'].includes(op.status),
              )
            )
          "
          class="button"
          :disabled="busy"
          @click="undoing = detail"
        >
          <Undo2 :size="15" />{{
            detail.undo
              ? '继续撤销'
              : `撤销本次${detail.purpose === 'subtitle' ? '字幕刮削' : detail.purpose === 'scrape' ? '刮削' : '整理'}`
          }}
        </button>
      </div></template
    ></Modal
  ><Modal
    v-if="undoing"
    :title="`撤销这次${undoing.purpose === 'subtitle' ? '字幕刮削' : undoing.purpose === 'scrape' ? '刮削' : '整理'}？`"
    :locked="busy"
    @close="undoing = null"
    ><p>将撤销「{{ undoing.title }}」的文件操作。</p>
    <p v-if="undoing.purpose === 'organize'" class="notice error">
      整理撤销会核对目标文件的身份和大小，发现变化时停止对应操作；不扫描视频内容，同一文件被等长修改时无法据此识别。状态不明的操作需先人工核对。
    </p>
    <p class="muted">
      {{
        undoing.mode === 'move'
          ? '视频和字幕将恢复到原路径。原路径被占用时停止对应操作。'
          : '将移除本次创建的目标文件，来源文件保持原样。'
      }}<template v-if="undoing.purpose !== 'organize'">目标内容被修改时会停止，不会删除被替换的文件。</template>
      覆盖过的旧文件没有备份，撤销不会恢复其旧内容。
    </p>
    <template #footer
      ><button class="button" @click="undoing = null">保留整理结果</button
      ><button
        class="button primary"
        :disabled="busy"
        @click="recordAction(undoing!, 'undo')"
      >
        确认撤销
      </button></template
    ></Modal
  >
</template>

<style scoped>
.operation-filter { display:flex; align-items:center; gap:8px; margin:16px 0; font-size:13px; }
.operation-filter input { width:auto; }
.operation-list .operation-result { max-width:55%; text-align:right; white-space:normal; }

.subtitle-detail-summary { gap: 10px 18px; padding: 16px 0; font-size: 12px; line-height: 1.7; }
.subtitle-operation-list > article { display: grid; grid-template-columns: 74px minmax(0, 1fr) auto; align-items: start; gap: 12px 16px; padding: 16px 0; }
.subtitle-operation-list .operation-kind { justify-self: start; align-self: start; width: auto; font-size: 11px; line-height: 1.8; }
.subtitle-operation-list > article > div { min-width: 0; }
.subtitle-operation-list code { display: block; min-width: 0; line-height: 1.8; }
.subtitle-operation-list code > .eli-text { display: block; width: 100%; }
.subtitle-operation-list .operation-result { max-width: none; font-size: 11px; line-height: 1.8; }
 .subtitle-run-modal :deep(.modal-head h2) { line-height: 1.5; overflow-wrap: anywhere; }
.subtitle-run-modal :deep(.modal-head > div) { min-width: 0; }
.subtitle-run-modal :deep(.modal-head > .icon-button) { flex: none; align-self: flex-start; }
.subtitle-run-modal :deep(.modal-foot) { align-items: flex-start; gap: 12px 20px; }
.subtitle-run-modal :deep(.footer-buttons) { align-items: center; flex-wrap: wrap; justify-content: flex-end; gap: 8px; }
@media (max-width: 600px) {
  .subtitle-run-modal :deep(.modal-foot) { flex-direction: column; align-items: stretch; padding: 14px 16px; }
  .subtitle-run-modal :deep(.footer-buttons) { justify-content: flex-end; }
  .subtitle-run-modal :deep(.footer-buttons > .button) { min-height: 36px; padding: 8px 10px; }
  .subtitle-operation-list > article { grid-template-columns: minmax(0, 1fr) auto; gap: 6px 12px; }
  .subtitle-operation-list .operation-kind { grid-column: 1; }
  .subtitle-operation-list > article > div { grid-column: 1 / -1; grid-row: 2; }
  .subtitle-operation-list .operation-result { grid-column: 2; grid-row: 1; }
}
</style>
