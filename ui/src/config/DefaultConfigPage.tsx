import { useCallback, useEffect, useState } from 'react';
import { Alert, Button, Center, Loader } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { CheckCircledIcon } from '@radix-ui/react-icons';
import { ConnectError } from '@connectrpc/connect';

import { useClient } from '../api';
import { notifyGRPCError } from '../api/notifications';
import { ResourceService } from '../gen/api/pkg/api/resources/v1alpha1/resources_pb';
import { ConfigEditor } from './ConfigEditor';
import { defaultConfigContent, loadRouter, saveDefaultConfig, STARTER_CONFIG } from './defaultConfig';

export function DefaultConfigPage() {
  const client = useClient(ResourceService);
  const [savedContent, setSavedContent] = useState<string>();
  const [error, setError] = useState<string>();
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setError(undefined);
    try {
      setSavedContent(defaultConfigContent(await loadRouter(client)));
    } catch (e) {
      setError(ConnectError.from(e).message);
    }
  }, [client]);

  useEffect(() => { void load(); }, [load]);

  const save = async (content: string) => {
    setSaving(true);
    try {
      await saveDefaultConfig(client, content);
      setSavedContent(content);
      notifications.show({
        title: 'Default config updated',
        message: 'Success!',
        icon: <CheckCircledIcon />,
      });
    } catch (e) {
      notifyGRPCError('Failed to update default config', e);
    } finally {
      setSaving(false);
    }
  };

  if (error !== undefined) {
    return (
      <Alert color="red" title="Failed to load the default config">
        {error}
        <Button mt="md" display="block" variant="default" onClick={() => void load()}>Retry</Button>
      </Alert>
    );
  }
  if (savedContent === undefined) return <Center h="100%"><Loader /></Center>;

  return (
    <ConfigEditor
      initialContent={savedContent || STARTER_CONFIG}
      unsaved={savedContent === ''}
      saving={saving}
      onSave={save}
    />
  );
}
