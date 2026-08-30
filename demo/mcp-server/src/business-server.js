import { McpServer } from '@modelcontextprotocol/server';
import { z } from 'zod';

const FAQS = [
  {
    keyword: '收货地址',
    question: '如何修改收货地址？',
    answer: '订单未发货时，可在订单详情中修改收货地址；已发货订单请联系人工客服。',
  },
  {
    keyword: '退款',
    question: '如何申请退款？',
    answer: '进入订单详情选择申请退款，并按页面提示提交退款原因。',
  },
  {
    keyword: '发票',
    question: '如何申请发票？',
    answer: '在订单完成后进入订单详情，选择申请发票并填写抬头信息。',
  },
];

const ORDERS = new Map([
  [
    'ORDER-1001',
    {
      found: true,
      order_id: 'ORDER-1001',
      status: '运输中',
      logistics: '包裹已到达上海分拨中心',
    },
  ],
  [
    'ORDER-1002',
    {
      found: true,
      order_id: 'ORDER-1002',
      status: '已签收',
      logistics: '本人签收',
    },
  ],
]);

const faqOutputSchema = z.object({
  matched: z.boolean(),
  question: z.string().optional(),
  answer: z.string(),
});

const orderOutputSchema = z.object({
  found: z.boolean(),
  order_id: z.string(),
  status: z.string().optional(),
  logistics: z.string().optional(),
});

function toolResult(result) {
  return {
    content: [{ type: 'text', text: JSON.stringify(result) }],
    structuredContent: result,
  };
}

export function createBusinessMcpServer() {
  const server = new McpServer({
    name: 'qa-business-mcp',
    version: '1.0.0',
  });

  server.registerTool(
    'faq_search',
    {
      title: 'FAQ 查询',
      description: '根据用户问题查询业务 FAQ',
      inputSchema: z.object({
        question: z.string().trim().min(1).describe('用户提出的问题'),
      }),
      outputSchema: faqOutputSchema,
      annotations: {
        readOnlyHint: true,
        idempotentHint: true,
        openWorldHint: false,
      },
    },
    async ({ question }) => {
      const faq = FAQS.find((item) => question.includes(item.keyword));
      if (!faq) {
        return toolResult({
          matched: false,
          answer: '未找到匹配 FAQ，建议转人工客服。',
        });
      }

      return toolResult({
        matched: true,
        question: faq.question,
        answer: faq.answer,
      });
    },
  );

  server.registerTool(
    'order_lookup',
    {
      title: '订单查询',
      description: '根据订单号查询订单状态和物流',
      inputSchema: z.object({
        order_id: z.string().trim().min(1).describe('订单号，例如 ORDER-1001'),
      }),
      outputSchema: orderOutputSchema,
      annotations: {
        readOnlyHint: true,
        idempotentHint: true,
        openWorldHint: false,
      },
    },
    async ({ order_id: orderId }) => {
      const normalizedOrderId = orderId.toUpperCase();
      const order = ORDERS.get(normalizedOrderId);
      if (order) {
        return toolResult(order);
      }

      return toolResult({
        found: false,
        order_id: normalizedOrderId,
      });
    },
  );

  return server;
}
