import { Link } from 'react-router-dom';
import { Layout } from '../components/layout/Layout';
import { Ransom, Stamp } from '../components/zine/Zine';

const NotFound = () => (
  <Layout>
    <section className="container flex flex-col items-center py-24 text-center">
      <Stamp tone="failed" className="-rotate-6 text-3xl">
        404
      </Stamp>
      <Ransom
        as="h1"
        className="mt-10 justify-center text-4xl sm:text-6xl"
        words={[['PAGE', 'ink'], ['missing', 'serif'], ['from', 'serif'], ['the', 'red'], ['ZINE', 'box']]}
      />
      <p className="mt-8 max-w-sm font-type text-ink-soft">Someone tore this page out. The converter is still there.</p>
      <Link to="/" className="btn-ink mt-8">
        Back to the front page
      </Link>
    </section>
  </Layout>
);

export default NotFound;
