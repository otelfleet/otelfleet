import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { fn } from 'storybook/test';
import { ConfigEditor } from './ConfigEditor';
import { STARTER_CONFIG } from './defaultConfig';

const meta = {
  title: 'Config/ConfigEditor',
  component: ConfigEditor,
  args: { initialContent: STARTER_CONFIG, unsaved: false, saving: false, onSave: fn() },
  decorators: [
    (Story) => (
      <div style={{ height: '90vh', padding: 16, boxSizing: 'border-box' }}>
        <Story />
      </div>
    ),
  ],
  parameters: { layout: 'fullscreen' },
} satisfies Meta<typeof ConfigEditor>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Saved: Story = {};

export const NotSavedYet: Story = { args: { unsaved: true } };
