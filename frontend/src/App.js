import React from 'react';
import { BrowserRouter as Router, Routes, Route } from 'react-router-dom';
import './App.css';
import LandingPage from '@/pages/LandingPage';
import GamePage from '@/pages/GamePage';
import SignedInPage from '@/pages/SignedInPage';
import { SIGNED_IN_PATH } from '@/login';

function App() {
  return (
    <Router>
      <div className="App">
        <Routes>
          <Route path="/" element={<LandingPage />} />
          <Route path="/game" element={<GamePage />} />
          <Route path={SIGNED_IN_PATH} element={<SignedInPage />} />
        </Routes>
      </div>
    </Router>
  );
}

export default App;
