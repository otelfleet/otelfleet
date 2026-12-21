import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { useState } from 'react';
import { expect, fn, userEvent, waitFor, within } from 'storybook/test';
import { FleetHeatmap } from './FleetHeatmap';
import type { FleetHeatmapProps } from './FleetHeatmap';
import type { HeatmapDensity } from './HeatmapCell';
import { mockFleet } from './fleetMocks';
import { fleetRollup, sortExceptionsFirst } from './fleetModel';

function Controlled({ onSelect, ...props }: FleetHeatmapProps) {
    const [selectedId, setSelectedId] = useState(props.selectedId);
    return (
        <FleetHeatmap
            {...props}
            selectedId={selectedId}
            onSelect={(id) => {
                setSelectedId(id);
                onSelect(id);
            }}
        />
    );
}

const FLEET_12 = mockFleet({ seed: 1, count: 12, distribution: { ok: 6, warn: 3, error: 2, neutral: 1 } });
const FLEET_200 = mockFleet({ seed: 2, count: 200 });
const FLEET_2000 = mockFleet({ seed: 3, count: 2000 });

const meta = {
    title: 'Fleet/FleetHeatmap',
    component: FleetHeatmap,
    render: (args) => <Controlled {...args} />,
    args: { collectors: FLEET_12, density: 'tile', onSelect: fn() },
    parameters: { layout: 'padded' },
} satisfies Meta<typeof FleetHeatmap>;

export default meta;

type Story = StoryObj<typeof meta>;

const at = (collectors: typeof FLEET_12, density: HeatmapDensity): Story => ({ args: { collectors, density } });

export const Dot12 = at(FLEET_12, 'dot');
export const Dot200 = at(FLEET_200, 'dot');
export const Dot2000 = at(FLEET_2000, 'dot');
export const Tile12: Story = {
    args: { collectors: FLEET_12, density: 'tile' },
    play: async ({ canvasElement, args }) => {
        const buttons = within(canvasElement).getAllByRole('button');
        await userEvent.click(buttons[0]);
        await expect(args.onSelect).toHaveBeenCalledWith(sortExceptionsFirst(FLEET_12)[0].id);
        await expect(buttons[0]).toHaveAttribute('aria-pressed', 'true');
    },
};
export const Tile200 = at(FLEET_200, 'tile');
export const Tile2000 = at(FLEET_2000, 'tile');
export const Card12 = at(FLEET_12, 'card');
export const Card200 = at(FLEET_200, 'card');
export const Card2000 = at(FLEET_2000, 'card');

export const GroupedByRegion: Story = {
    args: { collectors: FLEET_200, density: 'tile', groupBy: 'region' },
    play: async ({ canvasElement }) => {
        const headings = within(canvasElement).getAllByRole('heading');
        await expect(headings.map((h) => h.firstChild?.textContent)).toEqual(['ap-south', 'eu-central', 'us-east', 'us-west']);
    },
};

export const Filtered: Story = {
    args: { collectors: FLEET_200, density: 'tile', filterTone: 'warn' },
    play: async ({ canvasElement }) => {
        const buttons = within(canvasElement).getAllByRole('button');
        await expect(buttons).toHaveLength(fleetRollup(FLEET_200).warn);
        for (const b of buttons) {
            await expect(b).toHaveAttribute('data-tone', 'warn');
        }
    },
};

export const FilteredEmpty: Story = {
    args: { collectors: FLEET_12, density: 'dot', filterTone: 'info' },
};

export const KeyboardNavigation: Story = {
    args: { collectors: FLEET_200, density: 'tile' },
    play: async ({ canvasElement }) => {
        const buttons = within(canvasElement).getAllByRole('button');
        await expect(buttons.filter((b) => b.tabIndex === 0)).toEqual([buttons[0]]);

        buttons[0].focus();
        await userEvent.keyboard('{ArrowRight}');
        await expect(buttons[1]).toHaveFocus();
        await waitFor(() => expect(buttons[1].tabIndex).toBe(0));
        await expect(buttons[0].tabIndex).toBe(-1);

        await userEvent.keyboard('{ArrowLeft}');
        await expect(buttons[0]).toHaveFocus();

        await userEvent.keyboard('{ArrowDown}');
        const below = document.activeElement as HTMLElement;
        await expect(below).not.toBe(buttons[0]);
        await expect(below.getBoundingClientRect().top).toBeGreaterThan(buttons[0].getBoundingClientRect().top);
        await expect(below.getBoundingClientRect().left).toBe(buttons[0].getBoundingClientRect().left);

        await userEvent.keyboard('{ArrowUp}');
        await expect(buttons[0]).toHaveFocus();

        await userEvent.keyboard('{Enter}');
        await expect(buttons[0]).toHaveAttribute('aria-pressed', 'true');
    },
};

export const Hover: Story = {
    args: { collectors: FLEET_12, density: 'tile' },
    play: async ({ canvasElement }) => {
        const first = within(canvasElement).getAllByRole('button')[0];
        await userEvent.hover(first);
        const name = sortExceptionsFirst(FLEET_12)[0].name;
        await waitFor(() => expect(within(document.body).getAllByText(name)).toHaveLength(2));
    },
};
