import "./Sidebar.css";

import { Col, Container, Row } from "react-bootstrap";
import { Scorebug } from "../../types";
import { Game } from "./Game";
import { Match } from "./Match";

export const Sidebar = ({ config, games, match }: Scorebug) => {
	return (
		<Container className="sidebar">
			{config.description && (
				<Row>
					<Col className="text-center header">{config.description}</Col>
				</Row>
			)}
			<Match {...match} />
			{games?.map((game, idx) => (
				<Game key={idx} {...game} />
			))}
		</Container>
	);
};
