// draw.io (diagrams.net) export of the explorer diagram, with the native AWS 2023 shapes of draw.io
// (names checked against draw.io's Sidebar-AWS4.js) and the current positions, containers and notes.
import type { GroupType, VEdge, VGroup, VNode } from '../../lib/explorer'

export interface DrawNode {
  id: string
  kind: 'resource' | 'group' | 'note'
  parent?: string
  x: number
  y: number
  w: number
  h: number
  node?: VNode
  group?: VGroup
  groupLabel?: string
  text?: string
}

const colors = {
  compute: '#ED7100',
  network: '#8C4FFF',
  database: '#C925D1',
  storage: '#7AA116',
  integration: '#E7157B',
  management: '#E7157B',
  security: '#DD344C',
  general: '#232F3D',
}

type Shape = [kind: 'svc' | 'res', name: string, color: keyof typeof colors]

const shapes: Record<string, Shape> = {
  'lambda:function': ['svc', 'lambda', 'compute'],
  'ecs:cluster': ['svc', 'ecs', 'compute'],
  'ecs:service': ['res', 'ecs_service', 'compute'],
  'ecs:task': ['res', 'ecs_task', 'compute'],
  'ecs:task-definition': ['res', 'container_1', 'compute'],
  'ecr:repository': ['svc', 'ecr', 'compute'],
  'eks:cluster': ['svc', 'eks', 'compute'],
  'ec2:instance': ['svc', 'ec2', 'compute'],
  'autoscaling:group': ['svc', 'ec2', 'compute'],
  'cloudfront:distribution': ['svc', 'cloudfront', 'network'],
  'cloudfront:function': ['res', 'cloudfront_functions', 'network'],
  'apigateway:rest-api': ['svc', 'api_gateway', 'integration'],
  'apigateway:http-api': ['svc', 'api_gateway', 'integration'],
  'elb:load-balancer': ['res', 'classic_load_balancer', 'network'],
  'elbv2:listener': ['svc', 'elastic_load_balancing', 'network'],
  'elbv2:rule': ['svc', 'elastic_load_balancing', 'network'],
  'elbv2:target-group': ['svc', 'elastic_load_balancing', 'network'],
  'rds:instance': ['svc', 'rds', 'database'],
  'rds:cluster': ['svc', 'aurora', 'database'],
  'dynamodb:table': ['svc', 'dynamodb', 'database'],
  'elasticache:cluster': ['svc', 'elasticache', 'database'],
  's3:bucket': ['svc', 's3', 'storage'],
  'efs:file-system': ['svc', 'elastic_file_system', 'storage'],
  'backup:plan': ['svc', 'backup', 'storage'],
  'sqs:queue': ['svc', 'sqs', 'integration'],
  'sns:topic': ['svc', 'sns', 'integration'],
  'events:rule': ['svc', 'eventbridge', 'integration'],
  'events:event-bus': ['svc', 'eventbridge', 'integration'],
  'ec2:vpc': ['svc', 'vpc', 'network'],
  'ec2:nat-gateway': ['res', 'nat_gateway', 'network'],
  'ec2:internet-gateway': ['res', 'internet_gateway', 'network'],
  'ec2:vpc-endpoint': ['res', 'endpoints', 'network'],
  'ec2:vpc-peering': ['res', 'peering', 'network'],
  'ec2:vpc-peering-connection': ['res', 'peering', 'network'],
  'ec2:transit-gateway-attachment': ['res', 'router', 'network'],
  'ec2:vpn-connection': ['res', 'router', 'network'],
  'ec2:route-table': ['res', 'router', 'network'],
  'ec2:network-acl': ['res', 'network_access_control_list', 'network'],
  'ec2:network-interface': ['res', 'elastic_network_interface', 'network'],
  'ec2:elastic-ip': ['res', 'elastic_ip_address', 'compute'],
  'ec2:security-group': ['res', 'generic_firewall', 'security'],
  'route53:hosted-zone': ['res', 'hosted_zone', 'network'],
  'wafv2:web-acl': ['svc', 'waf', 'security'],
  'acm:certificate': ['res', 'certificate_manager', 'security'],
  'kms:key': ['svc', 'key_management_service', 'security'],
  'secretsmanager:secret': ['svc', 'secrets_manager', 'security'],
  'iam:role': ['res', 'role', 'security'],
  'cognito-idp:userpool': ['svc', 'cognito', 'security'],
  'ssm:parameter': ['res', 'parameter_store', 'management'],
  'logs:log-group': ['res', 'cloudwatch_logs', 'management'],
  'cloudwatch:alarm': ['svc', 'cloudwatch_2', 'management'],
  'cloudtrail:trail': ['svc', 'cloudtrail', 'management'],
  'net:internet': ['res', 'internet', 'general'],
  'net:host': ['res', 'globe', 'general'],
  'net:cidr': ['res', 'servers', 'general'],
  'net:ip': ['res', 'client', 'general'],
  'ec2:prefix-list': ['res', 'servers', 'general'],
}

const services: Record<string, Shape> = {
  guardduty: ['svc', 'guardduty', 'security'],
  inspector2: ['svc', 'inspector', 'security'],
  ssm: ['svc', 'systems_manager', 'management'],
  iam: ['svc', 'identity_and_access_management', 'security'],
}

const label = 'labelPosition=right;verticalLabelPosition=middle;align=left;verticalAlign=middle;html=1;fontSize=12;fontStyle=0;spacingLeft=4;'

function shapeStyle(n: VNode): string {
  let s = shapes[n.type] || services[n.type.slice(0, n.type.indexOf(':'))] || (['res', 'generic_application', 'general'] as Shape)
  if (n.type === 'elbv2:load-balancer') s = ['res', n.sub?.startsWith('network') ? 'network_load_balancer' : 'application_load_balancer', 'network']
  const [kind, name, color] = s
  if (kind === 'svc')
    return `sketch=0;outlineConnect=0;fontColor=#232F3E;fillColor=${colors[color]};strokeColor=#ffffff;dashed=0;${label}aspect=fixed;shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.${name};`
  return `sketch=0;outlineConnect=0;fontColor=#232F3E;gradientColor=none;fillColor=${colors[color]};strokeColor=none;dashed=0;${label}aspect=fixed;pointerEvents=1;shape=mxgraph.aws4.${name};`
}

const groupBase = 'outlineConnect=0;gradientColor=none;html=1;whiteSpace=wrap;fontSize=12;fontStyle=0;container=1;pointerEvents=0;collapsible=0;recursiveResize=0;'
const groupStyles: Record<GroupType, string> = {
  region: groupBase + 'shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_region;strokeColor=#00A4A6;fillColor=none;verticalAlign=top;align=left;spacingLeft=30;fontColor=#147EBA;dashed=1;',
  vpc: groupBase + 'shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_vpc2;strokeColor=#8C4FFF;fillColor=none;verticalAlign=top;align=left;spacingLeft=30;fontColor=#AAB7B8;dashed=0;',
  'subnet-public': groupBase + 'shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_security_group;grStroke=0;strokeColor=#7AA116;fillColor=#F2F6E8;verticalAlign=top;align=left;spacingLeft=30;fontColor=#248814;dashed=0;',
  'subnet-private': groupBase + 'shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_security_group;grStroke=0;strokeColor=#00A4A6;fillColor=#E6F6F7;verticalAlign=top;align=left;spacingLeft=30;fontColor=#147EBA;dashed=0;',
  edge: groupBase + 'shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_aws_cloud_alt;strokeColor=#232F3E;fillColor=none;verticalAlign=top;align=left;spacingLeft=30;fontColor=#232F3E;dashed=0;',
  global: groupBase + 'shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_aws_cloud_alt;strokeColor=#232F3E;fillColor=none;verticalAlign=top;align=left;spacingLeft=30;fontColor=#232F3E;dashed=0;',
  external: 'rounded=0;whiteSpace=wrap;html=1;dashed=1;fillColor=none;strokeColor=#7D8998;fontColor=#5A6C86;verticalAlign=top;align=left;spacingLeft=10;container=1;collapsible=0;',
  account: groupBase + 'shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_account;strokeColor=#CD2264;fillColor=none;verticalAlign=top;align=left;spacingLeft=30;fontColor=#CD2264;dashed=1;',
}

const edgeColors: Record<string, string> = { traffic: '#1A73E8', network: '#E37400', access: '#9334E6', event: '#D01884', config: '#80868B', structure: '#9AA0A6' }
const edgeDash: Record<string, string> = { network: '6 4', access: '2 4', event: '8 3 2 3', config: '1 4', structure: '1 3' }

function attr(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/\n/g, '&#xa;')
}

function html(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

/** draw.io file (uncompressed XML) of the diagram as currently arranged. */
export function toDrawio(title: string, items: DrawNode[], edges: VEdge[], typeName: (t: string) => string): string {
  const ids = new Map<string, string>()
  items.forEach((it, i) => ids.set(it.id, 'c' + (i + 2)))
  const cells: string[] = []
  const round = (v: number) => Math.round(v * 10) / 10
  // containers first so that their children can refer to them
  const ordered = [...items].sort((a, b) => Number(a.kind !== 'group') - Number(b.kind !== 'group'))
  for (const it of ordered) {
    const id = ids.get(it.id)!
    const parent = (it.parent && ids.get(it.parent)) || '1'
    if (it.kind === 'group' && it.group) {
      const value = html(it.groupLabel || it.group.name) + (it.group.sub ? ' <span style="font-family:monospace;font-size:10px">' + html(it.group.sub) + '</span>' : '')
      cells.push(`<mxCell id="${id}" value="${attr(value)}" style="${attr(groupStyles[it.group.type] || groupStyles.global)}" vertex="1" parent="${parent}"><mxGeometry x="${round(it.x)}" y="${round(it.y)}" width="${round(it.w)}" height="${round(it.h)}" as="geometry"/></mxCell>`)
    } else if (it.kind === 'note') {
      cells.push(
        `<mxCell id="${id}" value="${attr(html(it.text || '').replace(/\n/g, '<br>'))}" style="shape=note;whiteSpace=wrap;html=1;backgroundOutline=1;darkOpacity=0.05;size=14;fillColor=#FFF4C2;strokeColor=#E8D77A;fontColor=#3D3500;align=left;verticalAlign=top;spacing=8;" vertex="1" parent="${parent}"><mxGeometry x="${round(it.x)}" y="${round(it.y)}" width="${round(it.w)}" height="${round(it.h)}" as="geometry"/></mxCell>`,
      )
    } else if (it.node) {
      const n = it.node
      const sub = [typeName(n.type), n.sub].filter(Boolean).join(' · ')
      const value = `<b>${html(n.name)}</b><br><span style="font-size:10px;color:#5F6368">${html(sub)}</span>`
      // icon of 40 px at the left of the box; the label sits on its right, like in the explorer
      cells.push(`<mxCell id="${id}" value="${attr(value)}" style="${attr(shapeStyle(n))}" vertex="1" parent="${parent}"><mxGeometry x="${round(it.x + 12)}" y="${round(it.y + 12)}" width="40" height="40" as="geometry"/></mxCell>`)
    }
  }
  edges.forEach((e, i) => {
    const s = ids.get(e.source)
    const t = ids.get(e.target)
    if (!s || !t || s === t) return
    const dash = edgeDash[e.class]
    const style = `edgeStyle=orthogonalEdgeStyle;rounded=1;orthogonalLoop=1;jettySize=auto;html=1;endArrow=block;endFill=1;strokeColor=${edgeColors[e.class] || '#1A73E8'};strokeWidth=${e.class === 'traffic' ? 2 : 1.5};${dash ? `dashed=1;dashPattern=${dash};` : ''}fontSize=10;fontColor=#5F6368;labelBackgroundColor=#FFFFFF;`
    cells.push(`<mxCell id="e${i}" value="${attr(html(e.label || ''))}" style="${attr(style)}" edge="1" parent="1" source="${s}" target="${t}"><mxGeometry relative="1" as="geometry"/></mxCell>`)
  })
  return (
    `<mxfile host="ArchAnalyser" type="device"><diagram id="archanalyser" name="${attr(title.slice(0, 120) || 'Architecture')}">` +
    `<mxGraphModel grid="1" gridSize="10" guides="1" tooltips="1" connect="1" arrows="1" fold="1" page="0" pageScale="1" math="0" shadow="0"><root><mxCell id="0"/><mxCell id="1" parent="0"/>` +
    cells.join('') +
    `</root></mxGraphModel></diagram></mxfile>`
  )
}
