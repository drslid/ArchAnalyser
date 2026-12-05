package collect

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2t "github.com/aws/aws-sdk-go-v2/service/ec2/types"

	"archanalyser/internal/graph"
)

// InternetID is the synthetic node standing for "anywhere on the Internet".
const InternetID = "internet"

func ec2Tags(ts []ec2t.Tag) map[string]string {
	if len(ts) == 0 {
		return nil
	}
	m := map[string]string{}
	for _, t := range ts {
		m[aws.ToString(t.Key)] = aws.ToString(t.Value)
	}
	return m
}

// PortLabel renders a protocol and port range ("tcp/443", "tcp/1024-65535", "all").
func PortLabel(proto string, from, to *int32) string {
	switch proto {
	case "-1", "all":
		return "all"
	case "6":
		proto = "tcp"
	case "17":
		proto = "udp"
	case "1":
		proto = "icmp"
	}
	if from == nil || to == nil || (aws.ToInt32(from) == -1) {
		return proto
	}
	f, t := aws.ToInt32(from), aws.ToInt32(to)
	if f == 0 && t == 65535 {
		return proto + "/all"
	}
	if f == t {
		return fmt.Sprintf("%s/%d", proto, f)
	}
	return fmt.Sprintf("%s/%d-%d", proto, f, t)
}

func (c *Ctx) cidrNode(cidr string) string {
	if cidr == "0.0.0.0/0" || cidr == "::/0" {
		c.G.Add(&graph.Node{ID: InternetID, Type: "net:internet", Name: "Internet"})
		return InternetID
	}
	id := "cidr:" + cidr
	c.G.Add(&graph.Node{ID: id, Type: "net:cidr", Name: cidr})
	return id
}

func (c *Ctx) sgARN(region, owner, id string) string {
	if owner == "" {
		owner = c.Account
	}
	return fmt.Sprintf("arn:%s:ec2:%s:%s:security-group/%s", c.Partition, region, owner, id)
}

func collectEC2(ctx context.Context, c *Ctx, region string) {
	cli := ec2.NewFromConfig(c.Cfg(region))
	vpcARN := func(id string) string { return c.arn("ec2", region, "vpc/"+id) }
	subnetARN := func(id string) string { return c.arn("ec2", region, "subnet/"+id) }

	// VPCs
	for p := ec2.NewDescribeVpcsPaginator(cli, &ec2.DescribeVpcsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeVpcs", region) {
			break
		}
		for _, v := range out.Vpcs {
			tags := ec2Tags(v.Tags)
			c.node(vpcARN(aws.ToString(v.VpcId)), "ec2:vpc", nameOf(tags, aws.ToString(v.VpcId)), region, tags, map[string]any{
				"vpcId": aws.ToString(v.VpcId), "cidr": aws.ToString(v.CidrBlock), "default": aws.ToBool(v.IsDefault),
			})
		}
	}

	// Subnets
	for p := ec2.NewDescribeSubnetsPaginator(cli, &ec2.DescribeSubnetsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeSubnets", region) {
			break
		}
		for _, s := range out.Subnets {
			tags := ec2Tags(s.Tags)
			id := subnetARN(aws.ToString(s.SubnetId))
			c.node(id, "ec2:subnet", nameOf(tags, aws.ToString(s.SubnetId)), region, tags, map[string]any{
				"subnetId": aws.ToString(s.SubnetId), "cidr": aws.ToString(s.CidrBlock), "az": aws.ToString(s.AvailabilityZone),
				"mapPublicIp": aws.ToBool(s.MapPublicIpOnLaunch), "vpcId": aws.ToString(s.VpcId),
			})
			c.G.Link(vpcARN(aws.ToString(s.VpcId)), id, graph.Contains, "", nil)
		}
	}

	// Route tables: decide which subnets are public and where traffic leaves.
	mainRT := map[string]string{} // vpc -> route table
	explicit := map[string]bool{}
	rtSubnets := map[string][]string{}
	rtEgress := map[string]string{}
	for p := ec2.NewDescribeRouteTablesPaginator(cli, &ec2.DescribeRouteTablesInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeRouteTables", region) {
			break
		}
		for _, rt := range out.RouteTables {
			rtID := aws.ToString(rt.RouteTableId)
			id := c.arn("ec2", region, "route-table/"+rtID)
			tags := ec2Tags(rt.Tags)
			var routes []map[string]string
			egress := "none"
			for _, r := range rt.Routes {
				dst := aws.ToString(r.DestinationCidrBlock)
				if dst == "" {
					dst = aws.ToString(r.DestinationIpv6CidrBlock)
				}
				if dst == "" {
					dst = aws.ToString(r.DestinationPrefixListId)
				}
				target, targetID := "", ""
				switch {
				case strings.HasPrefix(aws.ToString(r.GatewayId), "igw-"):
					target = aws.ToString(r.GatewayId)
					targetID = c.arn("ec2", region, "internet-gateway/"+target)
				case strings.HasPrefix(aws.ToString(r.GatewayId), "vgw-"):
					target = aws.ToString(r.GatewayId)
					targetID = c.arn("ec2", region, "vpn-gateway/"+target)
				case strings.HasPrefix(aws.ToString(r.GatewayId), "vpce-"):
					target = aws.ToString(r.GatewayId)
					targetID = c.arn("ec2", region, "vpc-endpoint/"+target)
				case r.NatGatewayId != nil:
					target = aws.ToString(r.NatGatewayId)
					targetID = c.arn("ec2", region, "natgateway/"+target)
				case r.TransitGatewayId != nil:
					target = aws.ToString(r.TransitGatewayId)
					targetID = c.arn("ec2", region, "transit-gateway/"+target)
				case r.VpcPeeringConnectionId != nil:
					target = aws.ToString(r.VpcPeeringConnectionId)
					targetID = c.arn("ec2", region, "vpc-peering-connection/"+target)
				case r.NetworkInterfaceId != nil:
					target = aws.ToString(r.NetworkInterfaceId)
					targetID = c.arn("ec2", region, "network-interface/"+target)
				default:
					target = aws.ToString(r.GatewayId) // "local"
				}
				routes = append(routes, map[string]string{"destination": dst, "target": target, "state": string(r.State)})
				if targetID != "" {
					c.G.Link(id, targetID, graph.RouteVia, dst, nil)
				}
				if dst == "0.0.0.0/0" {
					switch {
					case strings.HasPrefix(target, "igw-"):
						egress = "internet-gateway"
					case strings.HasPrefix(target, "nat-"):
						egress = "nat-gateway"
					case strings.HasPrefix(target, "tgw-"):
						egress = "transit-gateway"
					case strings.HasPrefix(target, "pcx-"):
						egress = "peering"
					case strings.HasPrefix(target, "vgw-"):
						egress = "vpn"
					default:
						egress = target
					}
				}
			}
			rtEgress[rtID] = egress
			c.node(id, "ec2:route-table", nameOf(tags, rtID), region, tags, map[string]any{
				"routeTableId": rtID, "routes": routes, "defaultRoute": egress, "vpcId": aws.ToString(rt.VpcId),
			})
			c.G.Link(vpcARN(aws.ToString(rt.VpcId)), id, graph.Contains, "", nil)
			for _, a := range rt.Associations {
				if aws.ToBool(a.Main) {
					mainRT[aws.ToString(rt.VpcId)] = rtID
					c.G.Add(&graph.Node{ID: id, Props: map[string]any{"main": true}})
				}
				if sid := aws.ToString(a.SubnetId); sid != "" {
					explicit[sid] = true
					rtSubnets[rtID] = append(rtSubnets[rtID], sid)
				}
			}
		}
	}
	// Mark each subnet public/private from its (explicit or main) route table.
	for _, n := range c.G.Nodes() {
		if n.Type != "ec2:subnet" || n.Region != region || n.Account != c.Account {
			continue
		}
		sid, _ := n.Props["subnetId"].(string)
		vpc, _ := n.Props["vpcId"].(string)
		rt := ""
		for r, subs := range rtSubnets {
			for _, s := range subs {
				if s == sid {
					rt = r
				}
			}
		}
		if rt == "" && !explicit[sid] {
			rt = mainRT[vpc]
		}
		if rt == "" {
			continue
		}
		c.G.Add(&graph.Node{ID: n.ID, Props: map[string]any{"routeTable": rt, "defaultRoute": rtEgress[rt], "public": rtEgress[rt] == "internet-gateway"}})
		c.G.Link(c.arn("ec2", region, "route-table/"+rt), n.ID, graph.AttachedTo, "", nil)
	}

	// Internet gateways
	for p := ec2.NewDescribeInternetGatewaysPaginator(cli, &ec2.DescribeInternetGatewaysInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeInternetGateways", region) {
			break
		}
		for _, g := range out.InternetGateways {
			tags := ec2Tags(g.Tags)
			id := c.arn("ec2", region, "internet-gateway/"+aws.ToString(g.InternetGatewayId))
			c.node(id, "ec2:internet-gateway", nameOf(tags, aws.ToString(g.InternetGatewayId)), region, tags, nil)
			for _, a := range g.Attachments {
				c.G.Link(vpcARN(aws.ToString(a.VpcId)), id, graph.Contains, "", nil)
			}
		}
	}

	// NAT gateways
	for p := ec2.NewDescribeNatGatewaysPaginator(cli, &ec2.DescribeNatGatewaysInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeNatGateways", region) {
			break
		}
		for _, g := range out.NatGateways {
			if g.State == ec2t.NatGatewayStateDeleted {
				continue
			}
			tags := ec2Tags(g.Tags)
			id := c.arn("ec2", region, "natgateway/"+aws.ToString(g.NatGatewayId))
			var ips []string
			for _, a := range g.NatGatewayAddresses {
				if a.PublicIp != nil {
					ips = append(ips, aws.ToString(a.PublicIp))
				}
			}
			c.node(id, "ec2:nat-gateway", nameOf(tags, aws.ToString(g.NatGatewayId)), region, tags, map[string]any{
				"state": string(g.State), "publicIps": ips, "connectivity": string(g.ConnectivityType),
			})
			c.G.Link(id, subnetARN(aws.ToString(g.SubnetId)), graph.InSubnet, "", nil)
		}
	}

	// VPC endpoints
	for p := ec2.NewDescribeVpcEndpointsPaginator(cli, &ec2.DescribeVpcEndpointsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeVpcEndpoints", region) {
			break
		}
		for _, e := range out.VpcEndpoints {
			tags := ec2Tags(e.Tags)
			id := c.arn("ec2", region, "vpc-endpoint/"+aws.ToString(e.VpcEndpointId))
			c.node(id, "ec2:vpc-endpoint", nameOf(tags, aws.ToString(e.ServiceName)), region, tags, map[string]any{
				"service": aws.ToString(e.ServiceName), "endpointType": string(e.VpcEndpointType), "state": string(e.State),
			})
			c.G.Link(vpcARN(aws.ToString(e.VpcId)), id, graph.Contains, "", nil)
			for _, s := range e.SubnetIds {
				c.G.Link(id, subnetARN(s), graph.InSubnet, "", nil)
			}
			for _, sg := range e.Groups {
				c.G.Link(id, c.sgARN(region, "", aws.ToString(sg.GroupId)), graph.HasSG, "", nil)
			}
		}
	}

	// Peering connections (may cross accounts and regions)
	for p := ec2.NewDescribeVpcPeeringConnectionsPaginator(cli, &ec2.DescribeVpcPeeringConnectionsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeVpcPeeringConnections", region) {
			break
		}
		for _, pc := range out.VpcPeeringConnections {
			tags := ec2Tags(pc.Tags)
			id := c.arn("ec2", region, "vpc-peering-connection/"+aws.ToString(pc.VpcPeeringConnectionId))
			props := map[string]any{}
			if pc.Status != nil {
				props["status"] = string(pc.Status.Code)
			}
			for side, info := range map[string]*ec2t.VpcPeeringConnectionVpcInfo{"requester": pc.RequesterVpcInfo, "accepter": pc.AccepterVpcInfo} {
				if info == nil {
					continue
				}
				props[side] = map[string]string{"vpcId": aws.ToString(info.VpcId), "account": aws.ToString(info.OwnerId), "region": aws.ToString(info.Region), "cidr": aws.ToString(info.CidrBlock)}
				vid := fmt.Sprintf("arn:%s:ec2:%s:%s:vpc/%s", c.Partition, aws.ToString(info.Region), aws.ToString(info.OwnerId), aws.ToString(info.VpcId))
				if aws.ToString(info.OwnerId) != c.Account || aws.ToString(info.Region) != region {
					c.G.Add(&graph.Node{ID: vid, Type: "ec2:vpc", Name: aws.ToString(info.VpcId), Account: aws.ToString(info.OwnerId), Region: aws.ToString(info.Region), Props: map[string]any{"external": true, "cidr": aws.ToString(info.CidrBlock)}})
				}
				c.G.Link(id, vid, graph.Peers, side, nil)
			}
			c.node(id, "ec2:vpc-peering", nameOf(tags, aws.ToString(pc.VpcPeeringConnectionId)), region, tags, props)
		}
	}

	// Transit gateway attachments
	for p := ec2.NewDescribeTransitGatewayAttachmentsPaginator(cli, &ec2.DescribeTransitGatewayAttachmentsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeTransitGatewayAttachments", region) {
			break
		}
		for _, a := range out.TransitGatewayAttachments {
			tags := ec2Tags(a.Tags)
			id := c.arn("ec2", region, "transit-gateway-attachment/"+aws.ToString(a.TransitGatewayAttachmentId))
			c.node(id, "ec2:transit-gateway-attachment", nameOf(tags, aws.ToString(a.TransitGatewayAttachmentId)), region, tags, map[string]any{
				"transitGateway": aws.ToString(a.TransitGatewayId), "resourceType": string(a.ResourceType), "resourceId": aws.ToString(a.ResourceId),
				"owner": aws.ToString(a.TransitGatewayOwnerId), "state": string(a.State),
			})
			if a.ResourceType == ec2t.TransitGatewayAttachmentResourceTypeVpc {
				c.G.Link(vpcARN(aws.ToString(a.ResourceId)), id, graph.Contains, "", nil)
			}
		}
	}

	// Site-to-site VPN
	if out, err := cli.DescribeVpnConnections(ctx, &ec2.DescribeVpnConnectionsInput{}); c.ok(err, "DescribeVpnConnections", region) {
		for _, v := range out.VpnConnections {
			tags := ec2Tags(v.Tags)
			id := c.arn("ec2", region, "vpn-connection/"+aws.ToString(v.VpnConnectionId))
			up := 0
			for _, t := range v.VgwTelemetry {
				if t.Status == ec2t.TelemetryStatusUp {
					up++
				}
			}
			c.node(id, "ec2:vpn-connection", nameOf(tags, aws.ToString(v.VpnConnectionId)), region, tags, map[string]any{
				"state": string(v.State), "tunnelsUp": up, "vpnGateway": aws.ToString(v.VpnGatewayId), "transitGateway": aws.ToString(v.TransitGatewayId),
			})
			if v.VpnGatewayId != nil {
				c.G.Link(c.arn("ec2", region, "vpn-gateway/"+aws.ToString(v.VpnGatewayId)), id, graph.RouteVia, "vpn", nil)
			}
		}
	}

	// Managed prefix lists (names make SG rules readable, e.g. CloudFront origin-facing)
	plNames := map[string]string{}
	for p := ec2.NewDescribeManagedPrefixListsPaginator(cli, &ec2.DescribeManagedPrefixListsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeManagedPrefixLists", region) {
			break
		}
		for _, pl := range out.PrefixLists {
			plNames[aws.ToString(pl.PrefixListId)] = aws.ToString(pl.PrefixListName)
		}
	}

	// Security groups and their rules
	for p := ec2.NewDescribeSecurityGroupsPaginator(cli, &ec2.DescribeSecurityGroupsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeSecurityGroups", region) {
			break
		}
		for _, sg := range out.SecurityGroups {
			tags := ec2Tags(sg.Tags)
			id := c.sgARN(region, aws.ToString(sg.OwnerId), aws.ToString(sg.GroupId))
			c.node(id, "ec2:security-group", aws.ToString(sg.GroupName), region, tags, map[string]any{
				"groupId": aws.ToString(sg.GroupId), "description": aws.ToString(sg.Description), "vpcId": aws.ToString(sg.VpcId),
				"ingress": rules(sg.IpPermissions, plNames), "egress": rules(sg.IpPermissionsEgress, plNames),
			})
			if sg.VpcId != nil {
				c.G.Link(vpcARN(aws.ToString(sg.VpcId)), id, graph.Contains, "", nil)
			}
			for _, perm := range sg.IpPermissions {
				label := PortLabel(aws.ToString(perm.IpProtocol), perm.FromPort, perm.ToPort)
				for _, r := range perm.IpRanges {
					c.G.Link(c.cidrNode(aws.ToString(r.CidrIp)), id, graph.Allows, label, nil)
				}
				for _, r := range perm.Ipv6Ranges {
					c.G.Link(c.cidrNode(aws.ToString(r.CidrIpv6)), id, graph.Allows, label, nil)
				}
				for _, pl := range perm.PrefixListIds {
					plid := aws.ToString(pl.PrefixListId)
					pid := "prefix-list:" + plid
					c.G.Add(&graph.Node{ID: pid, Type: "ec2:prefix-list", Name: firstNonEmpty(plNames[plid], plid), Region: region})
					c.G.Link(pid, id, graph.Allows, label, nil)
				}
				for _, pair := range perm.UserIdGroupPairs {
					src := c.sgARN(region, aws.ToString(pair.UserId), aws.ToString(pair.GroupId))
					if aws.ToString(pair.UserId) != "" && aws.ToString(pair.UserId) != c.Account {
						c.G.Add(&graph.Node{ID: src, Type: "ec2:security-group", Name: aws.ToString(pair.GroupId), Account: aws.ToString(pair.UserId), Region: region, Props: map[string]any{"external": true}})
					}
					c.G.Link(src, id, graph.Allows, label, nil)
				}
			}
		}
	}

	// Network ACLs
	for p := ec2.NewDescribeNetworkAclsPaginator(cli, &ec2.DescribeNetworkAclsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeNetworkAcls", region) {
			break
		}
		for _, acl := range out.NetworkAcls {
			tags := ec2Tags(acl.Tags)
			id := c.arn("ec2", region, "network-acl/"+aws.ToString(acl.NetworkAclId))
			var entries []map[string]any
			for _, e := range acl.Entries {
				ports := "all"
				if e.PortRange != nil {
					ports = PortLabel(aws.ToString(e.Protocol), e.PortRange.From, e.PortRange.To)
				}
				entries = append(entries, map[string]any{"rule": aws.ToInt32(e.RuleNumber), "egress": aws.ToBool(e.Egress), "action": string(e.RuleAction),
					"cidr": firstNonEmpty(aws.ToString(e.CidrBlock), aws.ToString(e.Ipv6CidrBlock)), "ports": ports})
			}
			c.node(id, "ec2:network-acl", nameOf(tags, aws.ToString(acl.NetworkAclId)), region, tags, map[string]any{"default": aws.ToBool(acl.IsDefault), "entries": entries})
			for _, a := range acl.Associations {
				c.G.Link(id, subnetARN(aws.ToString(a.SubnetId)), graph.AttachedTo, "", nil)
			}
		}
	}

	// Network interfaces: link IPs and SGs to whatever owns them (resolved in analyze).
	for p := ec2.NewDescribeNetworkInterfacesPaginator(cli, &ec2.DescribeNetworkInterfacesInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeNetworkInterfaces", region) {
			break
		}
		for _, ni := range out.NetworkInterfaces {
			id := c.arn("ec2", region, "network-interface/"+aws.ToString(ni.NetworkInterfaceId))
			var ips []string
			for _, a := range ni.PrivateIpAddresses {
				ips = append(ips, aws.ToString(a.PrivateIpAddress))
			}
			props := map[string]any{
				"eniId": aws.ToString(ni.NetworkInterfaceId), "privateIps": ips, "description": aws.ToString(ni.Description),
				"interfaceType": string(ni.InterfaceType), "requester": aws.ToString(ni.RequesterId), "status": string(ni.Status),
			}
			if ni.Association != nil && ni.Association.PublicIp != nil {
				props["publicIp"] = aws.ToString(ni.Association.PublicIp)
			}
			if ni.Attachment != nil && ni.Attachment.InstanceId != nil {
				props["instanceId"] = aws.ToString(ni.Attachment.InstanceId)
			}
			c.node(id, "ec2:network-interface", aws.ToString(ni.NetworkInterfaceId), region, ec2Tags(ni.TagSet), props)
			c.G.Link(id, subnetARN(aws.ToString(ni.SubnetId)), graph.InSubnet, "", nil)
			for _, g := range ni.Groups {
				c.G.Link(id, c.sgARN(region, "", aws.ToString(g.GroupId)), graph.HasSG, "", nil)
			}
		}
	}

	// Instances
	for p := ec2.NewDescribeInstancesPaginator(cli, &ec2.DescribeInstancesInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeInstances", region) {
			break
		}
		for _, r := range out.Reservations {
			for _, in := range r.Instances {
				if in.State != nil && in.State.Name == ec2t.InstanceStateNameTerminated {
					continue
				}
				tags := ec2Tags(in.Tags)
				id := c.arn("ec2", region, "instance/"+aws.ToString(in.InstanceId))
				props := map[string]any{
					"instanceId": aws.ToString(in.InstanceId), "instanceType": string(in.InstanceType), "privateIp": aws.ToString(in.PrivateIpAddress),
					"publicIp": aws.ToString(in.PublicIpAddress), "image": aws.ToString(in.ImageId),
				}
				if in.State != nil {
					props["state"] = string(in.State.Name)
				}
				if in.IamInstanceProfile != nil {
					props["instanceProfile"] = aws.ToString(in.IamInstanceProfile.Arn)
				}
				c.node(id, "ec2:instance", nameOf(tags, aws.ToString(in.InstanceId)), region, tags, props)
				if in.SubnetId != nil {
					c.G.Link(id, subnetARN(aws.ToString(in.SubnetId)), graph.InSubnet, "", nil)
				}
				for _, g := range in.SecurityGroups {
					c.G.Link(id, c.sgARN(region, "", aws.ToString(g.GroupId)), graph.HasSG, "", nil)
				}
			}
		}
	}

	// Elastic IPs
	if out, err := cli.DescribeAddresses(ctx, &ec2.DescribeAddressesInput{}); c.ok(err, "DescribeAddresses", region) {
		for _, a := range out.Addresses {
			tags := ec2Tags(a.Tags)
			id := c.arn("ec2", region, "elastic-ip/"+firstNonEmpty(aws.ToString(a.AllocationId), aws.ToString(a.PublicIp)))
			c.node(id, "ec2:elastic-ip", nameOf(tags, aws.ToString(a.PublicIp)), region, tags, map[string]any{
				"publicIp": aws.ToString(a.PublicIp), "associated": a.AssociationId != nil, "instanceId": aws.ToString(a.InstanceId), "eni": aws.ToString(a.NetworkInterfaceId),
			})
			if a.NetworkInterfaceId != nil {
				c.G.Link(id, c.arn("ec2", region, "network-interface/"+aws.ToString(a.NetworkInterfaceId)), graph.AttachedTo, "", nil)
			}
		}
	}
}

func rules(perms []ec2t.IpPermission, plNames map[string]string) []map[string]any {
	var out []map[string]any
	for _, p := range perms {
		var sources []string
		for _, r := range p.IpRanges {
			sources = append(sources, aws.ToString(r.CidrIp))
		}
		for _, r := range p.Ipv6Ranges {
			sources = append(sources, aws.ToString(r.CidrIpv6))
		}
		for _, pl := range p.PrefixListIds {
			sources = append(sources, firstNonEmpty(plNames[aws.ToString(pl.PrefixListId)], aws.ToString(pl.PrefixListId)))
		}
		for _, g := range p.UserIdGroupPairs {
			sources = append(sources, aws.ToString(g.GroupId))
		}
		out = append(out, map[string]any{"ports": PortLabel(aws.ToString(p.IpProtocol), p.FromPort, p.ToPort), "sources": sources})
	}
	return out
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}
