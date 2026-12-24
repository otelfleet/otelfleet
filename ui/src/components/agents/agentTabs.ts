export const AGENT_TABS = ['health', 'details', 'config', 'history'] as const;

export type AgentTab = (typeof AGENT_TABS)[number];

export const AGENT_TAB_LABELS: Record<AgentTab, string> = {
    health: 'Health',
    details: 'Details',
    config: 'Effective Config',
    history: 'History',
};

export function isAgentTab(value: string | null | undefined): value is AgentTab {
    return AGENT_TABS.includes(value as AgentTab);
}
