import { useState, useCallback, useEffect, type FC } from 'react'
import { Link, Outlet, useRouterState } from '@tanstack/react-router'
import { apiBaseUrl, login, logout } from '../api/auth';
import { notifications, Notifications } from '@mantine/notifications';
import ColorSchemeContext from '../contexts/ColorSchemeContext';
import { useColorScheme } from '../contexts/useColorScheme';
import { theme, cssVariablesResolver } from '../theme/theme';
import { AppFrame } from './frame/AppFrame';
import { PageColumn } from './page/PageColumn';
import { RouterCommandPalette } from '../palette/CommandPalette';
import { PaletteTrigger } from '../palette/PaletteTrigger';

import {
    MantineProvider,
    Button,
    Stack,
    NavLink,
    Text,
    ActionIcon,
    useComputedColorScheme,
    type MantineColorScheme,
} from '@mantine/core';
import { useLocalStorage } from '@mantine/hooks'
import { GitHubLogoIcon, DashboardIcon, SunIcon, MoonIcon, StackIcon, IdCardIcon, RocketIcon, MixerHorizontalIcon, CubeIcon, ArchiveIcon, FileTextIcon, LockClosedIcon, GearIcon, LayersIcon, BackpackIcon, ActivityLogIcon, ReaderIcon, TextAlignLeftIcon, CheckboxIcon } from '@radix-ui/react-icons';
import { COMPONENT_ENTITY_TYPES, COLLECTOR_ENTITY_TYPES } from '../resources/entityTypes';

const ColorSchemeToggle: FC = () => {
    const { toggleColorScheme } = useColorScheme();
    const computedColorScheme = useComputedColorScheme('light');

    return (
        <ActionIcon
            onClick={toggleColorScheme}
            variant="default"
            size="lg"
            radius="xl"
            aria-label="Toggle color scheme"
        >
            {computedColorScheme === 'light' ? <MoonIcon /> : <SunIcon />}
        </ActionIcon>
    );
};

const NAV_GROUP_PREFIXES: Record<string, string[]> = {
    mgmt: ['/tokens', '/rbac', '/registries'],
    registries: ['/registries'],
    configs: ['/resources'],
    components: COMPONENT_ENTITY_TYPES.map((entityType) => `/resources/${entityType.slug}`),
    collectors: ['/deployments', '/configfilter', '/metrics', '/logs', '/traces', '/validation'],
};

function navGroupsContaining(pathname: string): string[] {
    return Object.entries(NAV_GROUP_PREFIXES)
        .filter(([, prefixes]) => prefixes.some((prefix) => pathname.startsWith(prefix)))
        .map(([group]) => group);
}

const FleetNav: FC = () => {
    const pathname = useRouterState({ select: (state) => state.location.pathname });
    const [openedGroups, setOpenedGroups] = useState<ReadonlySet<string>>(() => new Set(navGroupsContaining(pathname)));

    useEffect(() => {
        setOpenedGroups((current) => new Set([...current, ...navGroupsContaining(pathname)]));
    }, [pathname]);

    const isCurrent = (to: string) => pathname === to;
    const isOpened = (group: string) => openedGroups.has(group);
    const toggleGroup = (group: string) => setOpenedGroups((current) => {
        const next = new Set(current);
        if (!next.delete(group)) next.add(group);
        return next;
    });

    return (
        <Stack gap={2}>
            <NavLink
                component={Link}
                to="/"
                label="Explorer"
                leftSection={<DashboardIcon />}
                active={isCurrent('/')}
            />
            <NavLink
                label="Management"
                leftSection={<GearIcon />}
                opened={isOpened('mgmt')}
                onClick={() => toggleGroup('mgmt')}
            >
                <NavLink component={Link} to="/tokens" active={isCurrent("/tokens")} label="API tokens" leftSection={<IdCardIcon />} />
                <NavLink component={Link} to="/rbac" active={isCurrent("/rbac")} label="RBAC" leftSection={<LockClosedIcon />} />
                <NavLink
                    label="Registry"
                    leftSection={<ArchiveIcon />}
                    opened={isOpened('registries')}
                    onClick={(event) => {
                        event.preventDefault();
                        toggleGroup('registries');
                    }}
                >
                    <NavLink component={Link} to="/registries/config" active={isCurrent("/registries/config")} label="Config registry" leftSection={<FileTextIcon />} />
                    <NavLink component={Link} to="/registries/binary" active={isCurrent("/registries/binary")} label="Binary registry" leftSection={<CubeIcon />} />
                </NavLink>
            </NavLink>

            <NavLink
                label="Configs"
                leftSection={<LayersIcon />}
                opened={isOpened('configs')}
                onClick={() => toggleGroup('configs')}
            >
                {COLLECTOR_ENTITY_TYPES.map((entityType) => (
                    <NavLink
                        key={entityType.slug}
                        label={entityType.label}
                        leftSection={<entityType.icon />}
                        active={isCurrent(`/resources/${entityType.slug}`)}
                        renderRoot={(props) => (
                            <Link to="/resources/$type" params={{ type: entityType.slug }} {...props} />
                        )}
                    />
                ))}
                <NavLink
                    label="Components"
                    leftSection={<StackIcon />}
                    opened={isOpened('components')}
                    onClick={(event) => {
                        event.preventDefault();
                        toggleGroup('components');
                    }}
                >
                    {COMPONENT_ENTITY_TYPES.map((entityType) => (
                        <NavLink
                            key={entityType.slug}
                            label={entityType.label}
                            leftSection={<entityType.icon />}
                            active={isCurrent(`/resources/${entityType.slug}`)}
                            renderRoot={(props) => (
                                <Link to="/resources/$type" params={{ type: entityType.slug }} {...props} />
                            )}
                        />
                    ))}
                </NavLink>
            </NavLink>

            <NavLink
                label="Collectors"
                leftSection={<BackpackIcon />}
                opened={isOpened('collectors')}
                onClick={() => toggleGroup('collectors')}
            >
                <NavLink component={Link} to="/deployments" active={isCurrent("/deployments")} label="Deployments" leftSection={<RocketIcon />} />
                <NavLink component={Link} to="/configfilter" active={isCurrent("/configfilter")} label="Config Assignment" leftSection={<MixerHorizontalIcon />} />
                <NavLink component={Link} to="/metrics" active={isCurrent("/metrics")} label="Metrics" leftSection={<ActivityLogIcon />} />
                <NavLink component={Link} to="/logs" active={isCurrent("/logs")} label="Logs" leftSection={<ReaderIcon />} />
                <NavLink component={Link} to="/traces" active={isCurrent("/traces")} label="Traces" leftSection={<TextAlignLeftIcon />} />
                <NavLink component={Link} to="/validation" active={isCurrent("/validation")} label="Validation" leftSection={<CheckboxIcon />} />
            </NavLink>
        </Stack>
    );
};

const HeaderActions: FC<{ authEnabled: boolean }> = ({ authEnabled }) => (
    <>
        <PaletteTrigger />
        {authEnabled && <Button variant="subtle" color="gray" onClick={() => {
            void logout().catch((error) => notifications.show({ color: 'red', message: error.message }));
        }}>Sign out</Button>}
        <ColorSchemeToggle />
        <ActionIcon
            component="a"
            href="https://github.com/otelfleet"
            target="_blank"
            rel="noopener noreferrer"
            variant="default"
            size="lg"
            radius="xl"
            aria-label="otelfleet on GitHub"
        >
            <GitHubLogoIcon />
        </ActionIcon>
    </>
);

const Base: FC = () => {
    const [authEnabled, setAuthEnabled] = useState(false);
    useEffect(() => {
        const controller = new AbortController();
        fetch(new URL('/auth/me', apiBaseUrl), { credentials: 'include', signal: controller.signal })
            .then(async (response) => {
                if (response.status === 401) { login(); return; }
                if (!response.ok) throw new Error('Could not load session');
                const session = await response.json();
                setAuthEnabled(session.enabled);
            })
            .catch((error) => {
                if (!controller.signal.aborted) notifications.show({ color: 'red', message: error.message });
            });
        return () => controller.abort();
    }, []);

    const [colorScheme, setColorScheme] = useLocalStorage<MantineColorScheme>({
        key: 'mantine-color-scheme',
        defaultValue: 'auto',
    });

    const toggleColorScheme = useCallback(() => {
        setColorScheme((current) => {
            if (current === 'auto') return 'dark';
            if (current === 'dark') return 'light';
            return 'auto';
        });
    }, [setColorScheme]);

    return (
        <ColorSchemeContext.Provider value={{ colorScheme, setColorScheme, toggleColorScheme }}>
            <MantineProvider
                theme={theme}
                cssVariablesResolver={cssVariablesResolver}
                defaultColorScheme="auto"
                forceColorScheme={colorScheme === 'auto' ? undefined : colorScheme}
            >
                <Notifications />
                <RouterCommandPalette />
                <AppFrame
                    logo={
                        <>
                            <img src={`${import.meta.env.BASE_URL}otelfleet.png`} alt="" />
                            <Text fw={600} c="var(--fleet-text-strong)">otelfleet</Text>
                        </>
                    }
                    headerActions={<HeaderActions authEnabled={authEnabled} />}
                    nav={<FleetNav />}
                >
                    <PageColumn>
                        <Outlet />
                    </PageColumn>
                </AppFrame>
            </MantineProvider>
        </ColorSchemeContext.Provider>
    )
}

export default Base;
