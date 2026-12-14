import { createApp } from 'vue'
import App from './App.vue'

const app = createApp(App)

// 全局错误兜底：任何一个渲染期异常都不该让整页白屏。
// 有错时把信息打到控制台，并在页面上留一个可见的提示，便于发现问题而不是面对白屏。
app.config.errorHandler = (err, _instance, info) => {
  console.error('[Vue error]', info, err)
  showFatal(`界面渲染出错：${(err as Error)?.message || err}`)
}

window.addEventListener('unhandledrejection', e => {
  console.error('[unhandledrejection]', e.reason)
})

function showFatal(msg: string) {
  let el = document.getElementById('fatal-overlay')
  if (!el) {
    el = document.createElement('div')
    el.id = 'fatal-overlay'
    el.style.cssText = 'position:fixed;left:0;right:0;bottom:0;z-index:9999;padding:10px 14px;' +
      'background:#fcebeb;color:#a32d2d;font:13px/1.5 -apple-system,"Segoe UI","Microsoft YaHei",sans-serif;' +
      'border-top:1px solid #e24b4a;white-space:pre-wrap'
    document.body.appendChild(el)
  }
  el.textContent = msg
}

if (!document.getElementById('app')?.childElementCount) {
  // 挂载失败时也给个可见提示，而不是一片空白
  setTimeout(() => {
    if (!document.querySelector('.layout')) showFatal('应用未能完成渲染，请查看控制台日志')
  }, 4000)
}

app.mount('#app')
