package collect

import (
	"context"
	"sort"

	"github.com/aws/aws-sdk-go-v2/aws"
	tagging "github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi"

	"archanalyser/internal/graph"
)

// collectTags reads the tags of the region's resources with the Resource Groups Tagging API, so
// tags are known for services whose own API does not return them (Lambda, DynamoDB, SQS…).
// Untagged resources are absent from the answer: a complete read means "no tag" for them.
func collectTags(ctx context.Context, c *Ctx, region string) {
	c.readTags(ctx, region, region, nil)
}

// collectTagsGlobal reads the tags of global resources (CloudFront, Route 53), kept in us-east-1.
func collectTagsGlobal(ctx context.Context, c *Ctx, region string) {
	c.readTags(ctx, region, "global", []string{"cloudfront:distribution", "route53:hostedzone"})
}

func (c *Ctx) readTags(ctx context.Context, region, key string, types []string) {
	cli := tagging.NewFromConfig(c.Cfg(region))
	found := map[string]map[string]string{}
	in := &tagging.GetResourcesInput{ResourcesPerPage: aws.Int32(100), ResourceTypeFilters: types}
	for p := tagging.NewGetResourcesPaginator(cli, in); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "GetResources", region) {
			return
		}
		for _, m := range out.ResourceTagMappingList {
			tags := map[string]string{}
			for _, t := range m.Tags {
				tags[aws.ToString(t.Key)] = aws.ToString(t.Value)
			}
			found[aws.ToString(m.ResourceARN)] = tags
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for arn, tags := range found {
		c.tags[arn] = tags
	}
	c.tagRegions[key] = true
}

// applyTags merges the tags read with the tagging API into the resources collected (it never adds
// resources: the API also lists services ArchAnalyser does not draw).
func (c *Ctx) applyTags() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for arn, tags := range c.tags {
		if len(tags) > 0 && c.G.Get(arn) != nil {
			c.G.Add(&graph.Node{ID: arn, Tags: tags})
		}
	}
}

// TagRegions lists the regions (and "global") whose tags were read completely.
func (c *Ctx) TagRegions() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.tagRegions))
	for r := range c.tagRegions {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}
