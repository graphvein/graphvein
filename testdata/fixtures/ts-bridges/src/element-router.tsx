import { Route, createBrowserRouter, createRoutesFromElements } from 'react-router';

// The <Route> elements are read where they stand: nothing is unread.
export const elementRouter = createBrowserRouter(createRoutesFromElements(<Route path="help" />));
