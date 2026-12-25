import { clone, create } from '@bufbuild/protobuf';
import { anyPack, anyUnpack } from '@bufbuild/protobuf/wkt';
import { Code, ConnectError, type Client } from '@connectrpc/connect';

import { CollectorConfigSchema } from '../gen/api/pkg/api/common/v1alpha1/common_pb';
import type { ResourceService } from '../gen/api/pkg/api/resources/v1alpha1/resources_pb';
import { RouterSchema, type Router } from '../gen/api/pkg/api/route/v1alpha1/route_pb';

const ROUTER_TYPE_URL = `type.googleapis.com/${RouterSchema.typeName}`;
const ROUTER_KEY = 'global';
const YAML_CONTENT_TYPE = 'application/yaml';

type ResourceClient = Client<typeof ResourceService>;

export const STARTER_CONFIG = `receivers:
  otlp:
    protocols:
      grpc:
        endpoint: 0.0.0.0:4317
      http:
        endpoint: 0.0.0.0:4318

processors:
  batch: {}

exporters:
  debug:
    verbosity: basic

service:
  pipelines:
    traces:
      receivers: [otlp]
      processors: [batch]
      exporters: [debug]
    metrics:
      receivers: [otlp]
      processors: [batch]
      exporters: [debug]
    logs:
      receivers: [otlp]
      processors: [batch]
      exporters: [debug]
`;

export async function loadRouter(client: ResourceClient): Promise<Router> {
  try {
    const { entity } = await client.getEntity({ typeUrl: ROUTER_TYPE_URL, key: ROUTER_KEY });
    const router = entity?.obj && anyUnpack(entity.obj, RouterSchema);
    if (!router) throw new Error('Unexpected router response');
    return router;
  } catch (error) {
    if (ConnectError.from(error).code === Code.NotFound) return create(RouterSchema);
    throw error;
  }
}

export function defaultConfigContent(router: Router): string {
  return new TextDecoder().decode(router.defaultConfig?.content);
}

// Reloads the router so that saving only replaces its default config.
export async function saveDefaultConfig(client: ResourceClient, content: string): Promise<void> {
  const router = clone(RouterSchema, await loadRouter(client));
  router.defaultConfig = create(CollectorConfigSchema, {
    contentType: YAML_CONTENT_TYPE,
    content: new TextEncoder().encode(content),
  });
  await client.putEntity({
    entity: { typeUrl: ROUTER_TYPE_URL, key: ROUTER_KEY, obj: anyPack(RouterSchema, router) },
  });
}
