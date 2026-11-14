import type { ReactNode } from 'react';
import { AppShell, Burger } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import classes from './AppFrame.module.css';

export interface AppFrameProps {
    logo: ReactNode;
    headerActions?: ReactNode;
    nav: ReactNode;
    children: ReactNode;
}

const HEADER_HEIGHT = 56;
const SIDEBAR_WIDTH = 280;

export function AppFrame({ logo, headerActions, nav, children }: AppFrameProps) {
    const [navOpened, { toggle: toggleNav }] = useDisclosure();

    return (
        <AppShell
            padding={0}
            header={{ height: HEADER_HEIGHT }}
            navbar={{ width: SIDEBAR_WIDTH, breakpoint: 'sm', collapsed: { mobile: !navOpened } }}
            classNames={{ header: classes.header, navbar: classes.navbar, main: classes.main }}
        >
            <AppShell.Header>
                <div className={classes.logoCell}>
                    <Burger opened={navOpened} onClick={toggleNav} hiddenFrom="sm" size="sm" aria-label="Toggle navigation" />
                    {logo}
                </div>
                <div className={classes.headerBar}>{headerActions}</div>
            </AppShell.Header>
            <AppShell.Navbar>{nav}</AppShell.Navbar>
            <AppShell.Main>{children}</AppShell.Main>
        </AppShell>
    );
}
