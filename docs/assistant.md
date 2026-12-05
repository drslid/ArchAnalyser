# Assistant

The assistant answers questions about a scan and drafts documents (an architecture description, a review) in the user's language. It is **off by default**: an administrator turns it on and chooses a provider.

## What it does

Open the **Assistant** button in the explorer. It is focused on the scope on screen. Example questions:

- Describe this architecture in a few paragraphs.
- What is exposed to the Internet, and on which ports?
- Which IAM roles do the services use, and what can they do?
- Write an architecture document for this scope.
- What changed since the previous scan?
- What are the main risks, and what do you recommend?

The assistant calls **read-only tools** on the scan to look facts up: outline, search, resource details, diagram, tables, security group matrix, recommendations, comparisons between environments and with the previous scan, and a Markdown summary. It is told to cite resource names exactly, never to invent a resource, a port or a setting, and to point out what it could not verify. Answers can be copied or the conversation downloaded as Markdown. Check important facts anyway: it is a language model.

## Providers

| Provider | Notes |
|---|---|
| **Amazon Bedrock** | Uses the server's IAM identity or a Bedrock API key (Converse API, any model of the region). Default region `eu-central-1` |
| **Anthropic API** | API key |
| **OpenAI API** or any **OpenAI-compatible** endpoint | API key and base URL |
| **Ollama** | A local model, base URL of the Ollama server |

Signing in with a ChatGPT subscription is not offered: it would reuse the identity of OpenAI's own Codex client.

## Turn it on

As an administrator, open **Configuration → Assistant**:

1. enable the assistant;
2. choose the provider and the model (required);
3. for Bedrock, the region and the authentication (IAM or API key); for OpenAI-compatible endpoints and Ollama, the endpoint URL (`http://` or `https://`); for API-key providers, the key (stored encrypted);
4. set the maximum answer length (256 to 64,000 tokens; 4,096 by default);
5. use **Test the assistant** to check that the provider answers.

With the Bedrock IAM method on ECS, deploy the template with `AllowBedrock=true` so that the task role may call Bedrock models (see [Installation](installation.md#aws-ecs-fargate)).

## What is sent to the provider

Questions and the **metadata looked up** (names, settings, relations, findings) are sent to the provider. Secret and variable values are never sent, because they are never read in the first place. Use Ollama or Bedrock in your own account if metadata must stay within your boundaries.

The assistant refuses link-local and instance metadata addresses (`169.254.169.254` and the like), so a misconfigured endpoint URL cannot be used to read the server's cloud credentials.

## Limits and usage

- Each user may send up to 60 assistant requests per hour.
- Token usage per month and model is shown to administrators in the configuration.
- The assistant never changes anything: its tools are read-only.
