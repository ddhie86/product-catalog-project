// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { beforeEach, expect, it, vi } from 'vitest';
import ProductDetailPage from './ProductDetailPage.jsx';

const api = vi.hoisted(() => ({ fetchProductById: vi.fn() }));
vi.mock('./services/catalogApi', () => api);

beforeEach(() => {
  vi.clearAllMocks();
  api.fetchProductById.mockResolvedValue({
    id: 'product-1',
    name: 'Produk',
    price: 12000,
    stock: 5,
    image_url: 'https://drive.example/main',
    images: [
      { id: 'image-1', image_url: 'https://drive.example/main', is_main: true, sort_order: 0 },
      { id: 'image-2', image_url: 'https://drive.example/second', is_main: false, sort_order: 1 },
    ],
  });
});

it('shows ordered gallery thumbnails and changes the product preview', async () => {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={['/products/product-1']}>
        <Routes>
          <Route path="/products/:id" element={<ProductDetailPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );

  const mainImage = await screen.findByRole('img', { name: 'Produk' });
  expect(mainImage).toHaveAttribute('src', 'https://drive.example/main');
  fireEvent.click(screen.getByRole('button', { name: 'Tampilkan gambar 2' }));
  await waitFor(() => expect(screen.getByRole('img', { name: 'Produk' })).toHaveAttribute('src', 'https://drive.example/second'));
});
