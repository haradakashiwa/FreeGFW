import { useEffect, useMemo, useState } from 'react'
import AceEditor from 'react-ace'
import { dump, load } from 'js-yaml'
import { Eye, Plus, Save, Trash2 } from 'lucide-react'
import 'ace-builds/src-noconflict/mode-yaml'
import 'ace-builds/src-noconflict/theme-github'
import 'ace-builds/src-noconflict/ext-language_tools'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
    useDeleteUserProfile,
    useGetUserProfile,
    usePreviewUserProfile,
    useUpdateUserProfile,
} from '@/apis/user'
import { useLanguageStore } from '@/store/useLanguageStore'

const emptyProxy = () => ({ name: '', type: 'socks5', server: '', port: 1080 })
const emptyGroup = () => ({ name: '', type: 'select', proxies: [] })

export function UserConfigEditor({ user, onSaved }) {
    const { t } = useLanguageStore()
    const { data, loading, refresh } = useGetUserProfile({ id: user?.id, run: !!user })
    const { trigger: previewProfile, loading: previewing } = usePreviewUserProfile({ id: user?.id })
    const { trigger: updateProfile, loading: saving } = useUpdateUserProfile({ id: user?.id })
    const { trigger: deleteProfile, loading: clearing } = useDeleteUserProfile({ id: user?.id })
    const [mode, setMode] = useState('structured')
    const [document, setDocument] = useState({})
    const [yamlContent, setYamlContent] = useState('')
    const [preview, setPreview] = useState('')
    const [error, setError] = useState('')

    useEffect(() => {
        if (!data) return
        const content = data.content || ''
        setYamlContent(content)
        setPreview(data.effective || '')
        try {
            setDocument(content.trim() ? (load(content) || {}) : {})
            setError('')
        } catch (e) {
            setError(e.message)
        }
    }, [data])

    const proxies = useMemo(() => Array.isArray(document.proxies) ? document.proxies : [], [document.proxies])
    const groups = Array.isArray(document['proxy-groups']) ? document['proxy-groups'] : []
    const rules = Array.isArray(document.rules) ? document.rules : []
    const dialerOptions = useMemo(() => {
        const names = [...(data?.generated_proxies || []), ...proxies.map(proxy => proxy.name).filter(Boolean)]
        return [...new Set(names)]
    }, [data?.generated_proxies, proxies])

    const updateDocument = (next) => {
        setDocument(next)
        setYamlContent(dump(next, { noRefs: true, lineWidth: -1 }))
        setError('')
    }

    const updateProxy = (index, key, value) => {
        const next = { ...document, proxies: proxies.map((proxy, i) => i === index ? { ...proxy, [key]: value } : proxy) }
        if (key === 'port') next.proxies[index].port = Number(value)
        if (key === 'dialer-proxy' && !value) delete next.proxies[index]['dialer-proxy']
        updateDocument(next)
    }

    const updateGroup = (index, key, value) => {
        const nextGroups = groups.map((group, i) => i === index ? { ...group, [key]: value } : group)
        updateDocument({ ...document, 'proxy-groups': nextGroups })
    }

    const switchMode = (nextMode) => {
        if (nextMode === 'structured') {
            try {
                const parsed = yamlContent.trim() ? (load(yamlContent) || {}) : {}
                if (typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error(t('config_root_object'))
                setDocument(parsed)
                setError('')
            } catch (e) {
                setError(e.message)
                return
            }
        }
        setMode(nextMode)
    }

    const handlePreview = async () => {
        try {
            setError('')
            const result = await previewProfile({ content: yamlContent })
            setPreview(result.effective)
            setMode('preview')
        } catch (e) {
            setError(e.message)
        }
    }

    const handleSave = async () => {
        try {
            setError('')
            await updateProfile({ content: yamlContent })
            await refresh()
            onSaved?.()
        } catch (e) {
            setError(e.message)
        }
    }

    if (loading && !data) return <div className="py-8 text-center text-sm text-gray-500">{t('loading')}</div>

    return (
        <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b pb-3">
                <div className="flex rounded-md border p-1">
                    {['structured', 'yaml', 'preview'].map(item => (
                        <button
                            key={item}
                            type="button"
                            onClick={() => item === 'preview' ? handlePreview() : switchMode(item)}
                            className={`h-8 px-3 text-sm ${mode === item ? 'bg-primary text-white' : 'hover:bg-gray-100'}`}
                        >
                            {t(`config_mode_${item}`)}
                        </button>
                    ))}
                </div>
                <div className="flex gap-2">
                    <Button size="sm" variant="outline" onClick={handlePreview} disabled={previewing}>
                        <Eye /> {t('preview')}
                    </Button>
                    <Button size="sm" onClick={handleSave} disabled={saving}>
                        <Save /> {t('save')}
                    </Button>
                </div>
            </div>

            {error && <div className="rounded-md bg-red-50 p-3 text-sm text-red-700">{error}</div>}

            {mode === 'structured' && (
                <div className="max-h-[60vh] space-y-5 overflow-y-auto pe-1">
                    <section>
                        <div className="mb-2 flex items-center justify-between">
                            <h3 className="text-sm font-medium">{t('system_generated_nodes')}</h3>
                        </div>
                        <div className="flex flex-wrap gap-2">
                            {(data?.generated_proxies || []).map(name => <span key={name} className="rounded border bg-gray-50 px-2 py-1 text-xs">{name}</span>)}
                        </div>
                    </section>

                    <section className="border-t pt-4">
                        <div className="mb-3 flex items-center justify-between">
                            <h3 className="text-sm font-medium">{t('custom_proxies')}</h3>
                            <Button size="sm" variant="outline" onClick={() => updateDocument({ ...document, proxies: [...proxies, emptyProxy()] })}>
                                <Plus /> {t('add_proxy')}
                            </Button>
                        </div>
                        <div className="space-y-3">
                            {proxies.map((proxy, index) => (
                                <div key={index} className="grid grid-cols-1 gap-2 rounded-md border p-3 md:grid-cols-12">
                                    <Input className="md:col-span-3" value={proxy.name || ''} placeholder={t('proxy_name')} onChange={e => updateProxy(index, 'name', e.target.value)} />
                                    <select className="h-9 rounded-md border bg-white px-2 text-sm md:col-span-2" value={proxy.type || 'socks5'} onChange={e => updateProxy(index, 'type', e.target.value)}>
                                        <option value="socks5">SOCKS5</option>
                                        <option value="http">HTTP</option>
                                    </select>
                                    <Input className="md:col-span-3" value={proxy.server || ''} placeholder={t('server_address')} onChange={e => updateProxy(index, 'server', e.target.value)} />
                                    <Input className="md:col-span-2" type="number" value={proxy.port || ''} placeholder={t('port')} onChange={e => updateProxy(index, 'port', e.target.value)} />
                                    <Button size="icon" variant="destructive" className="md:col-span-1" onClick={() => updateDocument({ ...document, proxies: proxies.filter((_, i) => i !== index) })}><Trash2 /></Button>
                                    <Input className="md:col-span-3" value={proxy.username || ''} placeholder={t('username')} onChange={e => updateProxy(index, 'username', e.target.value)} />
                                    <Input className="md:col-span-3" type="password" value={proxy.password || ''} placeholder={t('admin_password')} onChange={e => updateProxy(index, 'password', e.target.value)} />
                                    <select className="h-9 rounded-md border bg-white px-2 text-sm md:col-span-5" value={proxy['dialer-proxy'] || ''} onChange={e => updateProxy(index, 'dialer-proxy', e.target.value)}>
                                        <option value="">{t('direct_connection')}</option>
                                        {dialerOptions.filter(name => name !== proxy.name).map(name => <option key={name} value={name}>{name}</option>)}
                                    </select>
                                </div>
                            ))}
                        </div>
                    </section>

                    <section className="border-t pt-4">
                        <div className="mb-3 flex items-center justify-between">
                            <h3 className="text-sm font-medium">{t('proxy_groups')}</h3>
                            <Button size="sm" variant="outline" onClick={() => updateDocument({ ...document, 'proxy-groups': [...groups, emptyGroup()] })}><Plus /> {t('add_group')}</Button>
                        </div>
                        <div className="space-y-3">
                            {groups.map((group, index) => (
                                <div key={index} className="grid grid-cols-1 gap-2 rounded-md border p-3 md:grid-cols-12">
                                    <Input className="md:col-span-3" value={group.name || ''} placeholder={t('group_name')} onChange={e => updateGroup(index, 'name', e.target.value)} />
                                    <select className="h-9 rounded-md border bg-white px-2 text-sm md:col-span-2" value={group.type || 'select'} onChange={e => updateGroup(index, 'type', e.target.value)}>
                                        <option value="select">select</option><option value="url-test">url-test</option><option value="fallback">fallback</option>
                                    </select>
                                    <Input className="md:col-span-6" value={(group.proxies || []).join(', ')} placeholder={t('group_members')} onChange={e => updateGroup(index, 'proxies', e.target.value.split(',').map(v => v.trim()).filter(Boolean))} />
                                    <Button size="icon" variant="destructive" onClick={() => updateDocument({ ...document, 'proxy-groups': groups.filter((_, i) => i !== index) })}><Trash2 /></Button>
                                </div>
                            ))}
                        </div>
                    </section>

                    <section className="border-t pt-4">
                        <label className="mb-2 block text-sm font-medium">{t('rules')}</label>
                        <textarea className="min-h-28 w-full rounded-md border p-3 font-mono text-sm" value={rules.join('\n')} onChange={e => updateDocument({ ...document, rules: e.target.value.split('\n').map(v => v.trim()).filter(Boolean) })} />
                    </section>
                </div>
            )}

            {mode === 'yaml' && <AceEditor mode="yaml" theme="github" value={yamlContent} onChange={setYamlContent} width="100%" height="60vh" setOptions={{ useWorker: false, tabSize: 2 }} />}
            {mode === 'preview' && <AceEditor mode="yaml" theme="github" value={preview} readOnly width="100%" height="60vh" setOptions={{ useWorker: false }} />}

            <div className="flex justify-between border-t pt-3">
                <Button variant="destructive" size="sm" disabled={clearing} onClick={async () => {
                    if (!window.confirm(t('clear_config_confirm'))) return
                    try {
                        await deleteProfile()
                        setDocument({})
                        setYamlContent('')
                        await refresh()
                    } catch (e) {
                        setError(e.message)
                    }
                }}><Trash2 /> {t('clear_config')}</Button>
                <span className="text-xs text-gray-500">Mihomo / Clash.Meta</span>
            </div>
        </div>
    )
}
