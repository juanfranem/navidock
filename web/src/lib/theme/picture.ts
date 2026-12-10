// The uploaded background picture (ADR 0091). The version comes from a
// response header, so it is checked here before it goes into a CSS url().
export const PICTURE_VERSION = /^[0-9a-f]{16}$/;

export interface PictureStyle {
	property: string;
	value: string;
	attribute: string;
}

/** What to set on <html> for the picture, or undefined for none (also in ?safe mode). */
export function pictureStyle(version: string | undefined, safe: boolean): PictureStyle | undefined {
	if (safe || !version || !PICTURE_VERSION.test(version)) return undefined;
	return {
		property: '--page-picture',
		value: `url("/api/background?v=${version}")`,
		attribute: 'data-nd-picture'
	};
}
