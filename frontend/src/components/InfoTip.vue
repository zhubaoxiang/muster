<script setup lang="ts">
// 轻量信息提示：页面上只留一个小问号，悬停或键盘聚焦（点击）时再展开说明
defineProps<{ text: string; align?: 'left' | 'center' | 'right' }>()
</script>

<template>
  <span class="tip" :class="align || 'center'" tabindex="0">
    <span class="tip-icon" aria-hidden="true">?</span>
    <span class="tip-bubble" role="tooltip">{{ text }}</span>
  </span>
</template>

<style scoped>
.tip {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  vertical-align: middle;
  margin-left: 5px;
  flex: none;
  outline: none;
}
.tip-icon {
  width: 14px;
  height: 14px;
  border-radius: 50%;
  border: 1px solid var(--border-strong);
  color: var(--text-dim);
  font-size: 10px;
  font-weight: 600;
  line-height: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: help;
  user-select: none;
  transition: color .15s, border-color .15s;
}
.tip:hover .tip-icon,
.tip:focus .tip-icon {
  color: var(--brand);
  border-color: var(--brand);
}
.tip-bubble {
  display: none;
  position: absolute;
  top: calc(100% + 6px);
  width: max-content;
  max-width: 300px;
  padding: 8px 10px;
  border-radius: 8px;
  background: var(--tip-bg);
  color: var(--tip-fg);
  border: 1px solid var(--tip-border, transparent);
  font-size: 12px;
  font-weight: 400;
  line-height: 1.6;
  text-align: left;
  white-space: pre-line;
  box-shadow: 0 6px 20px rgba(0, 0, 0, .22);
  z-index: 200;
  pointer-events: none;
}
.tip.center .tip-bubble { left: 50%; transform: translateX(-50%); }
.tip.left .tip-bubble { left: 0; }
.tip.right .tip-bubble { right: 0; }
.tip:hover .tip-bubble,
.tip:focus .tip-bubble { display: block; }
</style>
