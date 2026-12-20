import { useEffect, useRef, useState } from 'react';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { setTokenPrompt } from '@/api/client';

export function TokenDialog() {
  const [open, setOpen] = useState(false);
  const [token, setToken] = useState('');
  const resolveRef = useRef<((token: string | null) => void) | null>(null);

  useEffect(() => {
    setTokenPrompt(
      () =>
        new Promise((resolve) => {
          resolveRef.current = resolve;
          setToken('');
          setOpen(true);
        })
    );
    return () => setTokenPrompt(null);
  }, []);

  const finish = (value: string | null) => {
    resolveRef.current?.(value);
    resolveRef.current = null;
    setOpen(false);
  };

  return (
    <Dialog open={open} onOpenChange={(open) => !open && finish(null)}>
      <DialogContent>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            finish(token.trim() || null);
          }}
        >
          <DialogHeader>
            <DialogTitle>API Token Required</DialogTitle>
            <DialogDescription>
              Enter the server's APP_ADMIN_TOKEN. It is kept only for this
              browser tab.
            </DialogDescription>
          </DialogHeader>

          <div className="space-y-2 py-4">
            <Label htmlFor="api-token">Token</Label>
            <Input
              id="api-token"
              type="password"
              autoComplete="off"
              autoFocus
              value={token}
              onChange={(e) => setToken(e.target.value)}
            />
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => finish(null)}>
              Cancel
            </Button>
            <Button type="submit" disabled={!token.trim()}>
              Continue
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
