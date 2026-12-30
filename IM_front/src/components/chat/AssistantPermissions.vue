<script setup>
// 内置助手能做什么、哪些操作会先询问。规则由 agent_flow 执行，这里只是说明。
const open = defineModel('open', { type: Boolean, default: false })
const groups = [
  { title: '每次都先问你', note: '你允许以后才执行，没有自动通过的选项', items: [
    ['创建智能体', '卡片上可以改名称、工具和提示词'],
    ['创建会话并发出第一条消息', '以你的名义发送，会产生模型费用'],
    ['部署网页或服务', '部署后的地址没有登录校验，知道地址就能打开'],
    ['高危命令', 'rm、sudo、chmod、chown、dd、mkfs、kill、关机和重启，以及无法解析的命令'],
    ['修改工作目录以外的文件', '在工作目录里读写不需要问'],
  ] },
  { title: '你应用以后才生效', note: '先展示修改内容，不直接写入', items: [['协同修改文件', '在差异卡片上点应用']] },
  { title: '直接执行', note: '为了不频繁打断，不逐次询问', items: [
    ['普通命令、工作目录里的文件', '命令没有沙箱，只按命令名判断是否高危'],
    ['请其他智能体参与', '对方按自己的权限执行，不能再创建智能体'],
    ['记住、更正、忘记', '必须引用你的原话，并且会话开启了记忆'],
    ['提问、召回技能、展示产物、查看图片', '不修改任何内容'],
  ] },
  { title: '没有提供', note: '需要你自己在界面上操作', items: [
    ['删除智能体和会话，修改已有的智能体', '助手不能替你做，也不能给新智能体开自动通过'],
  ] },
]
</script>

<template>
  <a-modal v-model:open="open" title="AgentHub 助手的权限" :footer="null" :width="560">
    <p class="permission-tip">内置智能体，有全部工具，不能修改。</p>
    <section v-for="group in groups" :key="group.title" class="permission-group">
      <h3>{{ group.title }}</h3>
      <p>{{ group.note }}</p>
      <ul>
        <li v-for="[name, detail] in group.items" :key="name"><strong>{{ name }}</strong><span>{{ detail }}</span></li>
      </ul>
    </section>
  </a-modal>
</template>

<style scoped>
.permission-tip { margin: -4px 0 16px; color: var(--muted); font-size: 12px; }
.permission-group { margin-top: 18px; }
.permission-group h3 { margin: 0; font-size: 14px; font-weight: 600; }
.permission-group p { margin: 2px 0 8px; color: var(--muted); font-size: 12px; }
.permission-group ul { margin: 0; padding: 0; overflow: hidden; border: 1px solid var(--line); border-radius: var(--radius-md); list-style: none; }
.permission-group li { display: grid; gap: 2px; padding: 9px 14px; }
.permission-group li + li { border-top: 1px solid var(--line); }
.permission-group li strong { font-weight: 500; }
.permission-group li span { color: var(--muted); font-size: 12px; }
</style>
