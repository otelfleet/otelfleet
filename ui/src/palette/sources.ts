import { serviceClient } from '../api';
import { CollectorService } from '../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import { TokenService } from '../gen/api/pkg/api/bootstrap/v1alpha1/bootstrap_pb';
import { AGENT_TABS, AGENT_TAB_LABELS } from '../components/agents/agentTabs';
import type { PaletteSource } from './types';

export const collectorSource: PaletteSource = {
  label: 'Collector',
  load: async ({ signal }) => {
    const response = await serviceClient(CollectorService).listCollectors({ withStatus: false }, { signal });
    return response.collectors.flatMap(({ desc }) => desc ? [{
      value: desc.id,
      label: desc.friendlyName || desc.id,
      description: desc.id,
    }] : []);
  },
};

export const collectorTabSource: PaletteSource = {
  label: 'Tab',
  load: () => AGENT_TABS.map((tab) => ({ value: tab, label: AGENT_TAB_LABELS[tab] })),
};

export const tokenSource: PaletteSource = {
  label: 'Token',
  load: async ({ signal }) => {
    const response = await serviceClient(TokenService).listTokens({}, { signal });
    return response.tokens.map((token) => {
      const labels = Object.entries(token.labels).map(([k, v]) => `${k}=${v}`);
      return { value: token.ID, label: token.ID, description: labels.join(', '), keywords: labels };
    });
  },
};
