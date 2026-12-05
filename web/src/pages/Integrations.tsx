import { KeyRound } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { Link } from '../lib/router'
import { CopyField, PageHeader, Section } from '../components/ui'

/** REST API and MCP server: everything scripts and AI assistants need (keys live in the profile). */
export function IntegrationsPage() {
  const { t } = useI18n()
  const origin = window.location.origin
  const vscode = `{
  "servers": {
    "archanalyser": {
      "type": "http",
      "url": "${origin}/mcp",
      "headers": { "Authorization": "Bearer \${input:archanalyser-key}" }
    }
  },
  "inputs": [
    { "id": "archanalyser-key", "type": "promptString", "description": "ArchAnalyser API key", "password": true }
  ]
}`
  const stdio = `{
  "mcpServers": {
    "archanalyser": {
      "command": "archanalyser",
      "args": ["mcp", "--url", "${origin}"],
      "env": { "ARCHANALYSER_API_KEY": "aak_…" }
    }
  }
}`
  return (
    <div className="aa-enter flex flex-col gap-6">
      <PageHeader title={t('nav.api')} subtitle={t('integrations.subtitle')} />
      <Section title={t('profile.keys')} description={t('integrations.keysInProfile')}>
        <Link
          to="/profile?section=keys"
          className="inline-flex h-10 items-center gap-2 rounded-full bg-secondary-c px-5 text-sm font-medium text-on-secondary-c hover:brightness-95"
        >
          <KeyRound size={18} /> {t('integrations.openKeys')}
        </Link>
      </Section>
      <Section title={t('help.apiCurl')} description={t('integrations.restText')}>
        <div className="flex flex-col gap-4">
          <CopyField value={`curl -H "Authorization: Bearer $ARCHANALYSER_API_KEY" ${origin}/api/projects`} />
          <a href="/api/openapi.json" target="_blank" rel="noopener" className="w-fit max-w-full text-sm font-medium break-all text-primary hover:underline">
            {t('help.apiRef')} · {origin}/api/openapi.json
          </a>
        </div>
      </Section>
      <Section title={t('integrations.mcp')} description={t('integrations.mcpText')}>
        <div className="grid gap-4">
          <CopyField multiline wrap label={t('help.mcpHttp')} value={vscode} />
          <CopyField multiline wrap label={t('help.mcpStdio')} value={stdio} />
        </div>
      </Section>
    </div>
  )
}
