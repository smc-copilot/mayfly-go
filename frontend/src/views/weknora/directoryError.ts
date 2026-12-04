export function directoryError(error: unknown, t: (key: string) => string): string {
    const code = (error as { code?: number } | null)?.code;
    const keys: Record<number, string> = { 610: 'authExpired', 611: 'forbidden', 612: 'unsupported', 613: 'tooLarge', 614: 'upstreamError' };
    return t(`weknora.directory.${keys[code ?? 0] ?? 'upstreamError'}`);
}
