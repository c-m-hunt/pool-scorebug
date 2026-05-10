export const getHomeAndAwayColourClasses = (
  homeColour: string | null | undefined
): [string, string] => {
  if (!homeColour) {
    return ["", ""];
  }
  const awayColour = homeColour === "red" ? "yellow" : "red";
  return [`color-${homeColour}`, `color-${awayColour}`];
};
