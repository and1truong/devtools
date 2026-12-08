// Throws while the module runs.
const settings: { name: string } = JSON.parse("null");
const name = settings.name;

export default function Never() {
  return <p>{name}</p>;
}
