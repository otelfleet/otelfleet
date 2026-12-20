import {
    ActionIcon,
    Anchor,
    Button,
    Card,
    Code,
    Combobox,
    Input,
    Menu,
    Modal,
    NavLink,
    Paper,
    Popover,
    Title,
    createTheme,
    type CSSVariablesResolver,
} from '@mantine/core';
import classes from './overrides.module.css';

const sans = '"Inter Variable", "Inter", system-ui, sans-serif';
const mono = 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace';

export const theme = createTheme({
    fontFamily: sans,
    fontFamilyMonospace: mono,
    primaryColor: 'flame',
    primaryShade: 6,
    defaultRadius: 'md',
    colors: {
        flame: [
            '#fff1eb',
            '#ffe0d3',
            '#ffbea3',
            '#ff9b70',
            '#ff7d45',
            '#ff6a2b',
            '#ff5e1f',
            '#e44d10',
            '#cb430b',
            '#b13603',
        ],
        dark: [
            '#f5f5f5',
            '#d4d4d4',
            '#a3a3a3',
            '#737373',
            '#404040',
            '#333333',
            '#262626',
            '#1c1c1c',
            '#171717',
            '#0a0a0a',
        ],
    },
    headings: {
        fontFamily: sans,
        fontWeight: '500',
        sizes: {
            h1: { fontSize: '36px', lineHeight: '44px' },
            h2: { fontSize: '24px', lineHeight: '32px' },
            h3: { fontSize: '20px', lineHeight: '28px' },
            h4: { fontSize: '16px', lineHeight: '24px', fontWeight: '600' },
        },
    },
    components: {
        Title: Title.extend({ classNames: { root: classes.title } }),
        Button: Button.extend({
            defaultProps: { variant: 'default', radius: 'xl' },
            classNames: { root: classes.button },
        }),
        ActionIcon: ActionIcon.extend({ classNames: { root: classes.actionIcon } }),
        Anchor: Anchor.extend({ defaultProps: { fw: 500 } }),
        Input: Input.extend({ classNames: { input: classes.input } }),
        Paper: Paper.extend({ classNames: { root: classes.surface } }),
        Card: Card.extend({ classNames: { root: classes.surface } }),
        Modal: Modal.extend({ classNames: { content: classes.modal } }),
        Menu: Menu.extend({ classNames: { dropdown: classes.dropdown } }),
        Popover: Popover.extend({ classNames: { dropdown: classes.dropdown } }),
        Combobox: Combobox.extend({ classNames: { dropdown: classes.dropdown } }),
        NavLink: NavLink.extend({
            classNames: {
                root: classes.navLink,
                label: classes.navLinkLabel,
                section: classes.navLinkSection,
            },
        }),
        Code: Code.extend({ classNames: { root: classes.code } }),
    },
});

const schemeVariables = {
    '--mantine-color-body': 'var(--fleet-canvas)',
    '--mantine-color-text': 'var(--fleet-text)',
    '--mantine-color-bright': 'var(--fleet-text-strong)',
    '--mantine-color-dimmed': 'var(--fleet-text-subtle)',
    '--mantine-color-default': 'var(--fleet-control)',
    '--mantine-color-default-hover': 'var(--fleet-tint)',
    '--mantine-color-default-color': 'var(--fleet-text-strong)',
    '--mantine-color-default-border': 'var(--fleet-line)',
    '--mantine-color-anchor': 'var(--fleet-accent)',
};

export const cssVariablesResolver: CSSVariablesResolver = () => ({
    variables: {},
    light: schemeVariables,
    dark: schemeVariables,
});
