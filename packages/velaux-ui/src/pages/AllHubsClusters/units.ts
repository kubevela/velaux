/** gibibytes is a byte count in GiB, to one decimal place. */
export const gibibytes = (bytes: number): number => Math.round((bytes / 2 ** 30) * 10) / 10;
