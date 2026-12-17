import { t } from '@/lib/i18n'

export function localizeSystemMessage (content: string): string {
  const s = (content ?? '').trim()
  if (!s) return content
  let m: RegExpMatchArray | null

  if ((m = s.match(/^(.*?) 创建了「([\s\S]*)」$/))) {
    return t('sys.group.created', { nick: m[1] ?? '', name: m[2] ?? '' })
  }
  if ((m = s.match(/^(.*?) 加入了群聊$/))) {
    return t('sys.group.joined', { nick: m[1] ?? '' })
  }
  if ((m = s.match(/^你申请加入「([\s\S]*?)」被拒绝：([\s\S]*)$/))) {
    return t('sys.group.rejected', { name: m[1] ?? '', reason: m[2] ?? '' })
  }
  if ((m = s.match(/^(.*?) 关闭了全员禁言$/))) {
    return t('sys.group.muteAllOff', { nick: m[1] ?? '' })
  }
  if ((m = s.match(/^(.*?) 开启了全员禁言$/))) {
    return t('sys.group.muteAllOn', { nick: m[1] ?? '' })
  }
  if ((m = s.match(/^(.*?) 邀请了 ([\s\S]+?) 入群$/))) {
    return t('sys.group.invited', { nick: m[1] ?? '', target: m[2] ?? '' })
  }
  if ((m = s.match(/^(.*?) 将 ([\s\S]+?) 设为群管理员$/))) {
    return t('sys.group.setAdmin', { nick: m[1] ?? '', target: m[2] ?? '' })
  }
  if ((m = s.match(/^(.*?) 取消了 ([\s\S]+?) 的管理员$/))) {
    return t('sys.group.unsetAdmin', { nick: m[1] ?? '', target: m[2] ?? '' })
  }
  if ((m = s.match(/^已将 ([\s\S]+?) 移出群聊$/))) {
    return t('sys.group.kicked', { target: m[1] ?? '' })
  }
  if ((m = s.match(/^(.*?) 退出了群聊$/))) {
    return t('sys.group.left', { nick: m[1] ?? '' })
  }
  if ((m = s.match(/^已将群主转让给 ([\s\S]+)$/))) {
    return t('sys.group.transferred', { target: m[1] ?? '' })
  }
  return content
}
