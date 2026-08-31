import { useEffect, useState } from 'react'
import { Save } from 'lucide-react'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { useGetServerConfig, useUpdateServerConfig } from '@/apis/config'
import { useLanguageStore } from '@/store/useLanguageStore'

export function ServerConfigEditor({ onSaved }) {
    const { t } = useLanguageStore()
    const { data, loading, refresh } = useGetServerConfig()
    const { trigger: update, loading: updating } = useUpdateServerConfig()
    const [config, setConfig] = useState({})
    const [error, setError] = useState('')

    useEffect(() => {
        if (data?.config) setConfig(data.config)
    }, [data])

    const setValue = (key, value) => setConfig(current => ({ ...current, [key]: value }))
    const setNestedValue = (section, key, value) => setConfig(current => ({ ...current, [section]: { ...(current[section] || {}), [key]: value } }))
    const setHandshake = (key, value) => setConfig(current => ({
        ...current,
        tls: { ...(current.tls || {}), reality: { ...(current.tls?.reality || {}), handshake: { ...(current.tls?.reality?.handshake || {}), [key]: value } } }
    }))

    const handleSave = async () => {
        try {
            setError('')
            const patch = { ...config }
            delete patch.type
            const result = await update(patch)
            if (result?.config) setConfig(result.config)
            await refresh()
            onSaved?.()
        } catch (e) {
            setError(e.message)
        }
    }

    if (loading && !data) return <div className="py-6 text-center text-sm text-gray-500">{t('loading')}</div>
    const tls = config.tls || {}
    const reality = tls.reality || {}
    const handshake = reality.handshake || {}
    const transport = config.transport || {}

    return <div className="space-y-4">
        {error && <div className="rounded-md bg-red-50 p-3 text-sm text-red-700">{error}</div>}
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <label className="text-sm">{t('listen_address')}<Input className="mt-1" value={config.listen || ''} onChange={e => setValue('listen', e.target.value)} /></label>
            <label className="text-sm">{t('listen_port')}<Input className="mt-1" type="number" value={config.listen_port || ''} onChange={e => setValue('listen_port', Number(e.target.value))} /></label>
            {'flow' in config && <label className="text-sm">Flow<Input className="mt-1" value={config.flow || ''} onChange={e => setValue('flow', e.target.value)} /></label>}
            {'method' in config && <label className="text-sm">Method<Input className="mt-1" value={config.method || ''} onChange={e => setValue('method', e.target.value)} /></label>}
            {'up_mbps' in config && <label className="text-sm">{t('upload')} Mbps<Input className="mt-1" type="number" value={config.up_mbps || ''} onChange={e => setValue('up_mbps', Number(e.target.value))} /></label>}
            {'down_mbps' in config && <label className="text-sm">{t('download')} Mbps<Input className="mt-1" type="number" value={config.down_mbps || ''} onChange={e => setValue('down_mbps', Number(e.target.value))} /></label>}
        </div>
        {Object.keys(tls).length > 0 && <section className="space-y-3 border-t pt-4">
            <h3 className="text-sm font-medium">TLS</h3>
            <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={!!tls.enabled} onChange={e => setNestedValue('tls', 'enabled', e.target.checked)} />{t('tls_enabled')}</label>
            <label className="text-sm">{t('server_name')}<Input className="mt-1" value={tls.server_name || ''} onChange={e => setNestedValue('tls', 'server_name', e.target.value)} /></label>
            {Object.keys(reality).length > 0 && <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={!!reality.enabled} onChange={e => setNestedValue('tls', 'reality', { ...reality, enabled: e.target.checked })} />Reality</label>
                <label className="text-sm">{t('handshake_server')}<Input className="mt-1" value={handshake.server || ''} onChange={e => setHandshake('server', e.target.value)} /></label>
                <label className="text-sm">{t('handshake_port')}<Input className="mt-1" type="number" value={handshake.server_port || ''} onChange={e => setHandshake('server_port', Number(e.target.value))} /></label>
            </div>}
        </section>}
        {Object.keys(transport).length > 0 && <section className="space-y-3 border-t pt-4">
            <h3 className="text-sm font-medium">{t('transport')}</h3>
            <label className="text-sm">{t('transport_type')}<Input className="mt-1" value={transport.type || ''} onChange={e => setNestedValue('transport', 'type', e.target.value)} /></label>
            <label className="text-sm">Path<Input className="mt-1" value={transport.path || ''} onChange={e => setNestedValue('transport', 'path', e.target.value)} /></label>
        </section>}
        <div className="flex justify-end border-t pt-3"><Button onClick={handleSave} disabled={updating}><Save /> {t('save')}</Button></div>
    </div>
}
