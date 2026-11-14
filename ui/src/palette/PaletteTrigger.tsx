import { Button, Kbd } from '@mantine/core';
import { MagnifyingGlassIcon } from '@radix-ui/react-icons';
import { palette } from './store';

const MOD_KEY = /Mac|iPhone|iPad/.test(navigator.userAgent) ? '⌘' : 'Ctrl';

export function PaletteTrigger() {
  return (
    <Button
      variant="default"
      radius="xl"
      fw={400}
      c="dimmed"
      leftSection={<MagnifyingGlassIcon />}
      rightSection={<Kbd size="xs">{MOD_KEY} K</Kbd>}
      onClick={palette.open}
      aria-label="Open command palette"
    >
      Search
    </Button>
  );
}
