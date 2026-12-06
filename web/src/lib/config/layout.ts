/** Number of board columns for a container width (HA sections style). */
export function boardColumns(widthPx: number): number {
	if (widthPx < 600) return 1;
	if (widthPx < 960) return 2;
	if (widthPx < 1280) return 3;
	return 4;
}
