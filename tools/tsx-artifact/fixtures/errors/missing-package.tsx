// Imports a package that is not vendored.
import dayjs from "dayjs";

export default function Today() {
  return <p>{dayjs().format()}</p>;
}
